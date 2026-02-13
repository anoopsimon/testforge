package generate

import (
	"embed"
	"encoding/csv"
	"fmt"
	"strings"
)

//go:embed datasets/*.txt datasets/*.csv
var embeddedFS embed.FS

type suburbRow struct {
	Suburb   string
	Postcode string
	State    string
}

type auData struct {
	FirstNames   []string
	LastNames    []string
	SuburbRows   []suburbRow
	EmailDomains []string
	Streets      []string
	States       []string
}

func loadAUData() (*auData, error) {
	firstNames, err := readLines("datasets/first_names_au.txt")
	if err != nil {
		return nil, err
	}
	lastNames, err := readLines("datasets/last_names_au.txt")
	if err != nil {
		return nil, err
	}

	suburbRowsRaw, err := embeddedFS.ReadFile("datasets/suburbs_au.csv")
	if err != nil {
		return nil, err
	}
	rows, err := csv.NewReader(strings.NewReader(string(suburbRowsRaw))).ReadAll()
	if err != nil {
		return nil, fmt.Errorf("read suburbs csv: %w", err)
	}
	suburbRows := make([]suburbRow, 0, len(rows))
	for _, row := range rows {
		if len(row) < 3 {
			continue
		}
		suburbRows = append(suburbRows, suburbRow{Suburb: strings.TrimSpace(row[0]), Postcode: strings.TrimSpace(row[1]), State: strings.TrimSpace(row[2])})
	}
	if len(suburbRows) == 0 {
		return nil, fmt.Errorf("no suburb rows loaded")
	}

	return &auData{
		FirstNames: firstNames,
		LastNames:  lastNames,
		SuburbRows: suburbRows,
		EmailDomains: []string{
			"example.com.au",
			"mail.com.au",
			"testforge.dev",
			"acme.com.au",
		},
		Streets: []string{
			"George St",
			"Collins St",
			"Queen St",
			"King St",
			"Elizabeth St",
		},
		States: []string{"NSW", "VIC", "QLD", "WA", "SA", "TAS", "ACT", "NT"},
	}, nil
}

func readLines(path string) ([]string, error) {
	b, err := embeddedFS.ReadFile(path)
	if err != nil {
		return nil, err
	}
	parts := strings.Split(string(b), "\n")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		out = append(out, p)
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("empty dataset: %s", path)
	}
	return out, nil
}
