package wsbus

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/require"
	"uuid"

	"github.com/kkonst40/svc-chat/internal/domain/event"
	"github.com/kkonst40/svc-chat/internal/testutil"
)

func TestEncodeDecodeEnvelopePreservesEventPayload(t *testing.T) {
	recipients := []uuid.UUID{testutil.UserID, testutil.OtherUserID}
	payload := event.CreateMsgEvent{
		MsgID:    testutil.MessageID,
		UserID:   testutil.UserID,
		UserName: "alice",
		Text:     "hello",
		Attachments: []event.AttachmentMsgEvent{
			{
				ID:          uuid.New(),
				Kind:        "image",
				FileName:    "photo.jpg",
				Width:       640,
				Height:      480,
				ContentType: "image/jpeg",
				Size:        12345,
				URL:         "/api/media/1",
				ThumbURL:    "/api/media/1/thumb",
			},
		},
	}
	want := testutil.NewEvent(event.CreateMsg, testutil.ChatID, payload)

	data, err := encodeEnvelope(recipients, want)
	require.NoError(t, err)

	gotRecipients, gotEvent, err := decodeEnvelope(data)
	require.NoError(t, err)
	require.Equal(t, recipients, gotRecipients)
	require.Equal(t, want.Type, gotEvent.Type)
	require.Equal(t, want.ChatID, gotEvent.ChatID)

	rawPayload, ok := gotEvent.Payload.(json.RawMessage)
	require.True(t, ok, "payload must stay raw JSON to avoid changing field types")

	var gotPayload event.CreateMsgEvent
	require.NoError(t, json.Unmarshal(rawPayload, &gotPayload))
	require.Equal(t, payload.MsgID, gotPayload.MsgID)
	require.Equal(t, payload.UserID, gotPayload.UserID)
	require.Equal(t, payload.UserName, gotPayload.UserName)
	require.Equal(t, payload.Text, gotPayload.Text)
	require.Len(t, gotPayload.Attachments, 1)
	require.Equal(t, payload.Attachments[0].Size, gotPayload.Attachments[0].Size)
	require.Equal(t, payload.Attachments[0].Width, gotPayload.Attachments[0].Width)
}

func TestDecodeEnvelopeRejectsMalformedMessages(t *testing.T) {
	validEvent := `{"type":"CREATE_MESSAGE","chat_id":"` + testutil.ChatID.String() + `","payload":{}}`

	tests := []struct {
		name    string
		payload string
		wantErr string
	}{
		{
			name:    "invalid json",
			payload: `{`,
			wantErr: "unmarshal envelope",
		},
		{
			name:    "no recipients",
			payload: `{"recipients":[],"event":` + validEvent + `}`,
			wantErr: "no recipients",
		},
		{
			name:    "no event",
			payload: `{"recipients":["` + testutil.UserID.String() + `"]}`,
			wantErr: "no event",
		},
		{
			name:    "empty event type",
			payload: `{"recipients":["` + testutil.UserID.String() + `"],"event":{"type":"","chat_id":"` + testutil.ChatID.String() + `","payload":{}}}`,
			wantErr: "event type is empty",
		},
		{
			name:    "empty chat id",
			payload: `{"recipients":["` + testutil.UserID.String() + `"],"event":{"type":"CREATE_MESSAGE","chat_id":"00000000-0000-0000-0000-000000000000","payload":{}}}`,
			wantErr: "event chat_id is empty",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := decodeEnvelope([]byte(tt.payload))
			require.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestNewUsesDefaultChannel(t *testing.T) {
	bus := New(nil, "", nil)
	require.Equal(t, DefaultChannel, bus.channel)
}
