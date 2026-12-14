// Package wsticket issues one-time WebSocket tickets. The browser cannot
// attach an Authorization header to a WS handshake, so an authenticated
// client first exchanges its access token for a short-lived ticket and then
// connects to /connect with the ticket in the query string.
package wsticket

import (
	"net/http"

	"github.com/kkonst40/svc-chat/internal/api/handler"
	"github.com/kkonst40/svc-chat/internal/service/auth"
)

type Handler struct {
	tickets *auth.TicketStore
}

func New(tickets *auth.TicketStore) *Handler {
	return &Handler{tickets: tickets}
}

type ticketResponse struct {
	Ticket string `json:"ticket"`
}

// Issue exchanges the caller's valid access token for a single-use
// WebSocket ticket.
func (h *Handler) Issue(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	ticket, err := h.tickets.Issue(ctx, auth.GetUserID(ctx))
	if err != nil {
		handler.WriteError(ctx, w, err)
		return
	}

	handler.WriteJSON(ctx, w, http.StatusOK, ticketResponse{Ticket: ticket})
}
