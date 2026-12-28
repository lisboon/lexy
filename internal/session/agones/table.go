package agones

import "errors"

var (
	errNoTable = errors.New("the list of servers is not a table")
	errNoName  = errors.New("the list of servers has no names")
)

type table struct {
	Kind string `json:"kind"`
	Rows []struct {
		Cells []any `json:"cells"`
	} `json:"rows"`
}

func (t table) names() ([]string, error) {
	if t.Kind != "Table" {
		return nil, errNoTable
	}
	names := make([]string, len(t.Rows))
	for i, row := range t.Rows {
		if len(row.Cells) == 0 {
			return nil, errNoName
		}
		name, isText := row.Cells[0].(string)
		if !isText {
			return nil, errNoName
		}
		names[i] = name
	}
	return names, nil
}
