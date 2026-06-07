package realtime

import (
	"net/http"
	"time"

	"github.com/atlas-commerce/api/internal/platform/auth"
	"github.com/gin-gonic/gin"
	"github.com/gorilla/websocket"
)

var upgrader = websocket.Upgrader{
	ReadBufferSize:  1024,
	WriteBufferSize: 1024,
	// Same-origin is enforced by the deployment proxy; allow here for dev.
	CheckOrigin: func(*http.Request) bool { return true },
}

// Handler upgrades HTTP to WebSocket. Browsers can't set Authorization headers on
// WS, so the access token arrives as ?token=. Verified unless running in dev.
type Handler struct {
	hub      *Hub
	verifier *auth.Verifier
	devMode  bool
}

func NewHandler(hub *Hub, verifier *auth.Verifier, devMode bool) *Handler {
	return &Handler{hub: hub, verifier: verifier, devMode: devMode}
}

func (h *Handler) Register(rg *gin.RouterGroup) { rg.GET("/ws", h.serve) }

func (h *Handler) serve(c *gin.Context) {
	if token := c.Query("token"); token != "" {
		if _, err := h.verifier.Parse(token); err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "unauthorized"})
			return
		}
	} else if !h.devMode {
		c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"code": "unauthorized"})
		return
	}

	conn, err := upgrader.Upgrade(c.Writer, c.Request, nil)
	if err != nil {
		return
	}
	cl := &client{send: make(chan []byte, 64)}
	h.hub.register <- cl

	// Writer: drains the send channel to the socket with periodic pings.
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer func() { ticker.Stop(); conn.Close() }()
		for {
			select {
			case msg, ok := <-cl.send:
				if !ok {
					_ = conn.WriteMessage(websocket.CloseMessage, nil)
					return
				}
				if err := conn.WriteMessage(websocket.TextMessage, msg); err != nil {
					return
				}
			case <-ticker.C:
				if err := conn.WriteMessage(websocket.PingMessage, nil); err != nil {
					return
				}
			}
		}
	}()

	// Reader: we don't expect client messages; this detects disconnects.
	go func() {
		defer func() { h.hub.unregister <- cl }()
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()
}
