package printer

import (
	"encoding/json"
	"fmt"
	"io"

	"github.com/pterm/pterm"

	"github.com/formancehq/fctl/internal/membershipclient/v3/models/components"
	"github.com/formancehq/go-libs/v4/time"
)

func LogCursor(writer io.Writer, cursor *components.LogCursorData, withData bool) error {
	header := []string{"Identifier", "User", "Date", "Action"}

	if withData {
		header = append(header, "Data")
	}
	tableData := make([][]string, 0, len(cursor.GetData())+1)
	tableData = append(tableData, header)
	for _, log := range cursor.GetData() {
		line := []string{
			log.GetSeq(),
			func() string {
				if log.GetUserID() == "" {
					return "SYSTEM"
				}
				return log.GetUserID()
			}(),
			log.GetDate().Format(time.DateFormat),
			string(log.GetAction()),
		}

		if withData {
			data, err := formatLogData(log.GetData())
			if err != nil {
				return fmt.Errorf("format log %s: %w", log.GetSeq(), err)
			}
			line = append(line, data)
		}
		tableData = append(tableData, line)
	}

	if err := pterm.DefaultTable.
		WithHasHeader().
		WithWriter(writer).
		WithData(tableData).
		Render(); err != nil {
		return err
	}

	return Cursor(writer, &CursorData{
		HasMore:  cursor.GetHasMore(),
		PageSize: cursor.GetPageSize(),
		Next:     cursor.GetNext(),
		Previous: cursor.GetPrevious(),
	})
}

// The generated SDK can represent log data as an empty struct or a nullable map.
func formatLogData(data any) (string, error) {
	raw, err := json.Marshal(data)
	if err != nil {
		return "", err
	}
	switch string(raw) {
	case "null", "{}":
		return "", nil
	default:
		return string(raw), nil
	}
}
