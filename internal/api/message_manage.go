package api

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"
)

type setReadInput struct {
	ID   string `path:"id"`
	Body struct {
		IsRead bool `json:"isRead"`
	}
}

type inboxPathInput struct {
	InboxID string `path:"inboxId"`
}

// deleteBlobs removes raw sources of deleted messages. A failure leaves
// orphan blobs, which is harmless; it is logged, not returned.
func deleteBlobs(ctx context.Context, d Deps, keys []string) {
	if err := d.Blobs.Delete(ctx, keys...); err != nil {
		d.logger().WarnContext(ctx, "delete message blobs", "err", err, "count", len(keys))
	}
}

func registerMessageManagement(a huma.API, d Deps) {
	huma.Register(a, huma.Operation{
		OperationID:   "set-message-read",
		Method:        http.MethodPut,
		Path:          Prefix + "/v1/messages/{id}/read",
		Summary:       "Mark a message read or unread",
		Description:   "Read state is shared by every user of the inbox.",
		Tags:          []string{"Messages"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *setReadInput) (*struct{}, error) {
		if err := d.Messages.SetRead(ctx, in.ID, in.Body.IsRead); err != nil {
			return nil, storeErr(err, "message")
		}
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "delete-message",
		Method:        http.MethodDelete,
		Path:          Prefix + "/v1/messages/{id}",
		Summary:       "Delete a message",
		Tags:          []string{"Messages"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *messageInput) (*struct{}, error) {
		keys, err := d.Messages.Delete(ctx, in.ID)
		if err != nil {
			return nil, storeErr(err, "message")
		}
		if len(keys) == 0 {
			return nil, huma.Error404NotFound("message not found")
		}
		deleteBlobs(ctx, d, keys)
		return nil, nil
	})

	huma.Register(a, huma.Operation{
		OperationID:   "delete-inbox-messages",
		Method:        http.MethodDelete,
		Path:          Prefix + "/v1/inboxes/{inboxId}/messages",
		Summary:       "Delete every message of an inbox",
		Tags:          []string{"Messages"},
		DefaultStatus: http.StatusNoContent,
	}, func(ctx context.Context, in *inboxPathInput) (*struct{}, error) {
		if _, err := d.Inboxes.Get(ctx, in.InboxID); err != nil {
			return nil, storeErr(err, "inbox")
		}
		keys, err := d.Messages.DeleteAll(ctx, in.InboxID)
		if err != nil {
			return nil, storeErr(err, "message")
		}
		deleteBlobs(ctx, d, keys)
		return nil, nil
	})
}
