// Package audit is a cross-cutting subscriber module: it listens to domain events
// from every context and writes an append-only audit_log row. It is the canonical
// example of event-driven decoupling — no other module knows audit exists.
package audit

import (
	"context"
	"net/http"
	"strconv"
	"time"

	catalog "github.com/atlas-commerce/api/internal/modules/catalog/domain"
	identity "github.com/atlas-commerce/api/internal/modules/identity/domain"
	inventory "github.com/atlas-commerce/api/internal/modules/inventory/domain"
	orders "github.com/atlas-commerce/api/internal/modules/orders/domain"
	returns "github.com/atlas-commerce/api/internal/modules/returns/domain"
	"github.com/atlas-commerce/api/internal/platform/events"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct{ pool *pgxpool.Pool }

func New(pool *pgxpool.Pool, bus *events.Bus) *Module {
	m := &Module{pool: pool}

	bus.Subscribe("auth.login", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(identity.UserLoggedIn)
		m.write(ctx, &ev.UserID, "auth.login", "user", &ev.UserID, map[string]any{"ip": ev.IP})
	})
	bus.Subscribe("auth.registered", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(identity.UserRegistered)
		m.write(ctx, &ev.UserID, "auth.registered", "user", &ev.UserID, map[string]any{"role": ev.Role})
	})
	bus.Subscribe("auth.logout", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(identity.UserLoggedOut)
		m.write(ctx, &ev.UserID, "auth.logout", "session", &ev.SessionID, nil)
	})
	bus.Subscribe("inventory.reserved", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(inventory.StockReserved)
		m.write(ctx, nil, "inventory.reserved", "sku", &ev.SKUID, map[string]any{"qty": ev.Qty, "ref": ev.RefID})
	})
	bus.Subscribe("inventory.reservation_expired", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(inventory.ReservationExpired)
		m.write(ctx, nil, "inventory.reservation_expired", "sku", &ev.SKUID, map[string]any{"qty": ev.Qty})
	})
	bus.Subscribe("inventory.adjusted", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(inventory.StockAdjusted)
		m.write(ctx, ev.ActorID, "inventory.adjusted", "sku", &ev.SKUID, map[string]any{"warehouse_id": ev.WarehouseID, "qty_delta": ev.QtyDelta})
	})
	bus.Subscribe("inventory.transfer_created", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(inventory.TransferCreated)
		m.write(ctx, ev.ActorID, "inventory.transfer_created", "transfer", &ev.TransferID, nil)
	})
	bus.Subscribe("inventory.transfer_received", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(inventory.TransferReceived)
		m.write(ctx, ev.ActorID, "inventory.transfer_received", "transfer", &ev.TransferID, nil)
	})
	bus.Subscribe("catalog.product_created", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(catalog.ProductCreated)
		m.write(ctx, ev.ActorID, "catalog.product_created", "product", &ev.ProductID, map[string]any{"slug": ev.Slug})
	})
	bus.Subscribe("catalog.product_updated", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(catalog.ProductUpdated)
		m.write(ctx, ev.ActorID, "catalog.product_updated", "product", &ev.ProductID, map[string]any{"slug": ev.Slug})
	})
	bus.Subscribe("catalog.product_archived", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(catalog.ProductArchived)
		m.write(ctx, ev.ActorID, "catalog.product_archived", "product", &ev.ProductID, nil)
	})
	bus.Subscribe("order.placed", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(orders.OrderPlaced)
		m.write(ctx, ev.UserID, "order.placed", "order", &ev.OrderID, map[string]any{"total": ev.Total})
	})
	bus.Subscribe("order.state_changed", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(orders.OrderStateChanged)
		m.write(ctx, ev.ActorID, "order.state_changed", "order", &ev.OrderID, map[string]any{"from": ev.From, "to": ev.To})
	})
	bus.Subscribe("return.requested", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(returns.ReturnRequested)
		m.write(ctx, ev.ActorID, "return.requested", "return", &ev.ReturnID, map[string]any{"order_id": ev.OrderID})
	})
	bus.Subscribe("return.approved", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(returns.ReturnApproved)
		m.write(ctx, ev.ActorID, "return.approved", "return", &ev.ReturnID, nil)
	})
	bus.Subscribe("return.rejected", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(returns.ReturnRejected)
		m.write(ctx, ev.ActorID, "return.rejected", "return", &ev.ReturnID, nil)
	})
	bus.Subscribe("return.refunded", func(ctx context.Context, e events.DomainEvent) {
		ev := e.(returns.ReturnRefunded)
		m.write(ctx, ev.ActorID, "return.refunded", "return", &ev.ReturnID, map[string]any{"amount": ev.Amount})
	})
	return m
}

func (m *Module) RegisterAdmin(rg *gin.RouterGroup) {
	rg.GET("/admin/audit", m.list)
}

func (m *Module) list(c *gin.Context) {
	limit, _ := strconv.Atoi(c.DefaultQuery("limit", "100"))
	if limit < 1 || limit > 250 {
		limit = 100
	}
	rows, err := m.pool.Query(c.Request.Context(), `
SELECT a.id, a.action, a.entity_type, a.entity_id, a.metadata, a.created_at, u.email
FROM audit_log a LEFT JOIN users u ON u.id = a.actor_id
ORDER BY a.created_at DESC LIMIT $1`, limit)
	if err != nil {
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "an unexpected error occurred"})
		return
	}
	defer rows.Close()
	items := make([]gin.H, 0)
	for rows.Next() {
		var id uuid.UUID
		var action, entityType string
		var entityID *uuid.UUID
		var metadata map[string]any
		var createdAt time.Time
		var actorEmail *string
		if err := rows.Scan(&id, &action, &entityType, &entityID, &metadata, &createdAt, &actorEmail); err != nil {
			c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"code": "internal_error", "message": "an unexpected error occurred"})
			return
		}
		items = append(items, gin.H{
			"id": id, "action": action, "entity_type": entityType, "entity_id": entityID,
			"metadata": metadata, "created_at": createdAt, "actor_email": actorEmail,
		})
	}
	c.JSON(http.StatusOK, gin.H{"items": items})
}

func (m *Module) write(ctx context.Context, actor *uuid.UUID, action, entityType string, entityID *uuid.UUID, meta map[string]any) {
	if meta == nil {
		meta = map[string]any{}
	}
	const q = `INSERT INTO audit_log (id, actor_id, action, entity_type, entity_id, metadata)
	           VALUES ($1,$2,$3,$4,$5,$6)`
	// Best-effort: an audit failure must never break the originating action.
	_, _ = m.pool.Exec(ctx, q, uuid.New(), actor, action, entityType, entityID, meta)
}
