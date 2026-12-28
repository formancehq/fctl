package printer

import (
	"bytes"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/formancehq/fctl/internal/membershipclient/v3/models/components"
)

func TestFormatLogData(t *testing.T) {
	type logData map[string]any
	for _, data := range []any{struct{}{}, logData(nil), logData{}, (*logData)(nil), &logData{}} {
		got, err := formatLogData(data)
		require.NoError(t, err)
		require.Empty(t, got)
	}

	payload := logData{"changes": map[string]any{"enabled": false}, "count": 0}
	for _, data := range []any{payload, &payload} {
		got, err := formatLogData(data)
		require.NoError(t, err)
		require.JSONEq(t, `{"changes":{"enabled":false},"count":0}`, got)
	}
}

func TestLogCursorDataColumn(t *testing.T) {
	cursor := &components.LogCursorData{Data: []components.Log{{Seq: "42"}}}
	var out bytes.Buffer
	require.NoError(t, LogCursor(&out, cursor, false))
	require.NotContains(t, out.String(), "Data")
	out.Reset()
	require.NoError(t, LogCursor(&out, cursor, true))
	require.Contains(t, out.String(), "Data")
	require.NotContains(t, out.String(), "{}")
	require.NotContains(t, out.String(), "null")
}
