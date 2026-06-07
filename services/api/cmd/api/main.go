// Command api is the Atlas Commerce backend composition root.
// It loads config, opens infrastructure, builds the event bus, wires every module,
// and starts the HTTP server plus background workers. DI is explicit and greppable.
package main

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/atlas-commerce/api/internal/modules/analytics"
	"github.com/atlas-commerce/api/internal/modules/audit"
	"github.com/atlas-commerce/api/internal/modules/catalog"
	"github.com/atlas-commerce/api/internal/modules/checkout"
	"github.com/atlas-commerce/api/internal/modules/fraud"
	"github.com/atlas-commerce/api/internal/modules/identity"
	"github.com/atlas-commerce/api/internal/modules/inventory"
	"github.com/atlas-commerce/api/internal/modules/orders"
	ordersdomain "github.com/atlas-commerce/api/internal/modules/orders/domain"
	ordersinfra "github.com/atlas-commerce/api/internal/modules/orders/infra"
	"github.com/atlas-commerce/api/internal/modules/payments"
	"github.com/atlas-commerce/api/internal/modules/promotions"
	"github.com/atlas-commerce/api/internal/modules/returns"
	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/atlas-commerce/api/internal/platform/config"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/atlas-commerce/api/internal/platform/realtime"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

func main() {
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("config", "err", err)
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	pool, err := pgxpool.New(ctx, cfg.DatabaseDSN)
	if err != nil {
		log.Error("postgres", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if cfg.AutoMigrate {
		if err := runMigrations(ctx, pool, cfg.MigrationsPath); err != nil {
			log.Error("migrations", "err", err)
			os.Exit(1)
		}
		log.Info("migrations complete")
	}
	if cfg.AutoSeed {
		if err := seedDemoData(ctx, pool); err != nil {
			log.Error("demo seed", "err", err)
			os.Exit(1)
		}
		log.Info("demo seed complete")
	}

	// ── JWT keys → issuer/verifier ──
	priv, pub, err := loadKeyPair(cfg, log)
	if err != nil {
		log.Error("jwt keys", "err", err)
		os.Exit(1)
	}
	issuer := auth.NewIssuer(priv, cfg.AccessTokenTTL, time.Now)
	verifier := auth.NewVerifier(pub)

	bus := events.NewBus()
	auditMod := audit.New(pool, bus) // subscribes to domain events -> audit_log (event-driven)

	// ── Wire modules (the DI container; one per bounded context) ──
	id := identity.New(identity.Deps{
		Pool: pool, Bus: bus, Issuer: issuer, Verifier: verifier,
		Clock: time.Now, RefreshTTL: cfg.RefreshTokenTTL,
	})

	// Optional federated auth: verify Supabase access tokens against its JWKS and
	// provision customers on first sight. Enabled when ATLAS_SUPABASE_URL is set.
	var externalAuth auth.ExternalAuthenticator
	if cfg.SupabaseURL != "" {
		externalAuth = auth.NewSupabaseAuthenticator(auth.NewSupabaseVerifier(cfg.SupabaseURL), id)
		log.Info("supabase auth enabled", "url", cfg.SupabaseURL)
	}
	inv := inventory.New(inventory.Deps{
		Pool: pool, Bus: bus, Logger: log, Clock: time.Now,
		ReservationTTL: cfg.ReservationTTL, SweepInterval: cfg.SweepInterval,
	})
	cat := catalog.New(catalog.Deps{
		Pool: pool, Bus: bus, MeiliHost: cfg.MeiliHost, MeiliKey: cfg.MeiliKey,
	})
	invReserver := reserverAdapter{svc: inv.Service()}
	chk := checkout.New(checkout.Deps{
		Pool: pool, Bus: bus, Reserver: invReserver,
		Clock: time.Now, TTL: cfg.ReservationTTL,
	})
	var orderGateway ordersdomain.PaymentGateway
	if cfg.StripeEnabled() {
		orderGateway = ordersinfra.NewRecordedGateway(pool, "stripe")
		log.Info("stripe checkout enabled")
	}
	ord := orders.New(orders.Deps{
		Pool: pool, Bus: bus,
		Committer: invReserver,
		Checkout:  checkoutAdapter{svc: chk.Service()},
		Gateway:   orderGateway,
		Clock:     time.Now,
	})
	pay := payments.New(payments.Deps{
		Checkout:      paymentCheckoutAdapter{svc: chk.Service()},
		Orders:        paymentOrderAdapter{svc: ord.Service()},
		StripeKey:     cfg.StripeSecretKey,
		WebhookSecret: cfg.StripeWebhookSecret,
		StorefrontURL: cfg.StorefrontURL,
		Installments:  cfg.StripeInstallments,
		Clock:         time.Now,
	})
	fraudMod := fraud.New(pool, bus) // subscribes to order.placed
	ret := returns.New(returns.Deps{
		Pool: pool, Bus: bus, Restocker: invReserver,
		Orders: orderOwnerAdapter{svc: ord.Service()}, Clock: time.Now,
	})
	promo := promotions.New(pool, time.Now)
	ana := analytics.New(pool)

	// Realtime hub: fans the event bus out to connected Command Center operators.
	hub := realtime.NewHub(time.Now)
	hub.Subscribe(bus,
		"order.placed", "order.state_changed",
		"inventory.level_changed", "inventory.reservation_expired",
		"fraud.scored", "return.requested", "return.refunded", "checkout.started",
	)
	wsHandler := realtime.NewHandler(hub, verifier, cfg.Env == "development")

	// ── HTTP ──
	if cfg.Env != "development" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(requestIDMiddleware())
	r.Use(requestLogger(log))
	r.Use(securityHeaders())
	r.Use(gin.Recovery())
	r.Use(corsMiddleware(cfg.Env))
	r.GET("/healthz", func(c *gin.Context) { c.JSON(http.StatusOK, gin.H{"status": "ok"}) })
	r.GET("/readyz", func(c *gin.Context) {
		pingCtx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		if err := pool.Ping(pingCtx); err != nil {
			c.JSON(http.StatusServiceUnavailable, gin.H{"status": "degraded", "database": "unavailable"})
			return
		}
		c.JSON(http.StatusOK, gin.H{"status": "ready", "database": "ok"})
	})

	v1 := r.Group("/api/v1")

	// Public endpoints: token-issuing auth + storefront catalog reads + WS upgrade
	// (the WS handler authenticates via ?token internally).
	id.RegisterRoutes(v1)
	cat.RegisterStorefront(v1)
	pay.RegisterPublic(v1)
	wsHandler.Register(v1)

	// Authenticated endpoints: validate access token, then enforce per-route RBAC.
	authed := v1.Group("")
	authed.Use(auth.Authenticate(verifier, externalAuth))
	{
		invGroup := authed.Group("")
		invGroup.Use(auth.RequirePermission(auth.PermInventoryWrite))
		inv.RegisterRoutes(invGroup)

		catAdmin := authed.Group("")
		catAdmin.Use(auth.RequirePermission(auth.PermProductWrite))
		cat.RegisterAdmin(catAdmin)

		// Checkout + storefront orders + return requests: any authenticated user.
		chk.RegisterRoutes(authed)
		pay.RegisterStorefront(authed)
		ord.RegisterStorefront(authed)
		ret.RegisterStorefront(authed)

		// Admin order ops (list, FSM transitions) require order:write.
		ordAdmin := authed.Group("")
		ordAdmin.Use(auth.RequirePermission(auth.PermOrderWrite))
		ord.RegisterAdmin(ordAdmin)

		// Fraud monitoring (read) — fraud:read.
		fraudAdmin := authed.Group("")
		fraudAdmin.Use(auth.RequirePermission(auth.PermFraudRead))
		fraudMod.RegisterAdmin(fraudAdmin)

		// Returns approval/refund — return:write.
		retAdmin := authed.Group("")
		retAdmin.Use(auth.RequirePermission(auth.PermReturnWrite))
		ret.RegisterAdmin(retAdmin)

		// Coupon management — promotion:write.
		promoAdmin := authed.Group("")
		promoAdmin.Use(auth.RequirePermission(auth.PermPromotionWrite))
		promo.RegisterAdmin(promoAdmin)

		// Executive analytics — analytics:read.
		anaAdmin := authed.Group("")
		anaAdmin.Use(auth.RequirePermission(auth.PermAnalyticsRead))
		ana.RegisterAdmin(anaAdmin)

		auditAdmin := authed.Group("")
		auditAdmin.Use(auth.RequirePermission(auth.PermAuditRead))
		auditMod.RegisterAdmin(auditAdmin)
	}

	registerStaticApps(r, cfg.StorefrontDist, cfg.AdminDist)

	// ── Background workers ──
	go inv.StartSweeper(ctx)
	go hub.Run(ctx)

	srv := &http.Server{Addr: cfg.HTTPAddr, Handler: r}
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Error("http", "err", err)
			os.Exit(1)
		}
	}()

	<-ctx.Done()
	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = srv.Shutdown(shutdownCtx)
}

func loadKeyPair(cfg config.Config, log *slog.Logger) (*rsa.PrivateKey, *rsa.PublicKey, error) {
	priv, privErr := loadPrivateKey(cfg)
	pub, pubErr := loadPublicKey(cfg)
	if privErr == nil && pubErr == nil {
		return priv, pub, nil
	}
	log.Warn("jwt key files/env not available; generating ephemeral keypair")
	generated, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return nil, nil, err
	}
	return generated, &generated.PublicKey, nil
}

func loadPrivateKey(cfg config.Config) (*rsa.PrivateKey, error) {
	if cfg.JWTPrivateKeyPEM != "" {
		return auth.LoadPrivateKeyPEM(cfg.JWTPrivateKeyPEM)
	}
	return auth.LoadPrivateKey(cfg.JWTPrivateKeyPath)
}

func loadPublicKey(cfg config.Config) (*rsa.PublicKey, error) {
	if cfg.JWTPublicKeyPEM != "" {
		return auth.LoadPublicKeyPEM(cfg.JWTPublicKeyPEM)
	}
	return auth.LoadPublicKey(cfg.JWTPublicKeyPath)
}

// corsMiddleware allows the storefront/admin SPAs to call the API from the
// browser. Production origins come from ATLAS_CORS_ORIGINS; development also
// allows localhost on any port because Vite may move when 5173/5174 are busy.
func corsMiddleware(env string) gin.HandlerFunc {
	origins := os.Getenv("ATLAS_CORS_ORIGINS")
	allowed := make(map[string]bool)
	for _, o := range strings.Split(origins, ",") {
		if trimmed := strings.TrimSpace(o); trimmed != "" {
			allowed[trimmed] = true
		}
	}
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if allowed[origin] || (env == "development" && isLocalDevOrigin(origin)) {
			c.Header("Access-Control-Allow-Origin", origin)
			c.Header("Vary", "Origin")
			c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type")
			c.Header("Access-Control-Allow-Credentials", "true")
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func isLocalDevOrigin(origin string) bool {
	if origin == "" {
		return false
	}
	u, err := url.Parse(origin)
	if err != nil {
		return false
	}
	return (u.Scheme == "http" || u.Scheme == "https") &&
		(u.Hostname() == "localhost" || u.Hostname() == "127.0.0.1" || u.Hostname() == "::1")
}

func requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		requestID := c.GetHeader("X-Request-ID")
		if requestID == "" {
			requestID = uuid.NewString()
		}
		c.Header("X-Request-ID", requestID)
		c.Set("request_id", requestID)
		c.Next()
	}
}

func securityHeaders() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("X-Content-Type-Options", "nosniff")
		c.Header("X-Frame-Options", "DENY")
		c.Header("Referrer-Policy", "strict-origin-when-cross-origin")
		c.Next()
	}
}

func requestLogger(log *slog.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		if c.Request.URL.Path == "/healthz" {
			return
		}
		log.Info("http_request",
			"request_id", c.GetString("request_id"),
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", c.Writer.Status(),
			"latency_ms", time.Since(start).Milliseconds(),
		)
	}
}
