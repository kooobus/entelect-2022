package main

import (
	"encoding/csv"
	"fmt"
	"os"

	log "github.com/sirupsen/logrus"
)

// data tracker with keys of type K and datapoints of type T
type Tracker[K comparable, T any] struct {
	data     [][]T
	order    []K
	headings []string
}

func newTracker[K comparable, T any](env *Environment, order []K, headings []string) *Tracker[K, T] {
	return &Tracker[K, T]{
		data:     make([][]T, 0, env.config.maxTicks),
		order:    order,
		headings: headings,
	}
}

func (t *Tracker[K, T]) addRow(rawData map[K]T) {
	row := make([]T, len(t.order))

	for i, k := range t.order {
		row[i] = rawData[k]
	}

	t.data = append(t.data, row)
}

// exports this tracker's data to the given filename
func (t *Tracker[K, T]) export(name string) {
	// open file for writing
	f, err := os.Create(name)

	if err != nil {
		log.Fatalf("unable to open %s for exporting data, %s", name, err)
	}

	defer f.Close()

	// wrap it in a csv writer
	w := csv.NewWriter(f)

	// first write the row of headings
	if err = w.Write(t.headings); err != nil {
		log.Fatalf("error exporting tracker: %v", err)
	}

	// then iterate through all the rows and write them
	line := make([]string, len(t.headings))
	for _, row := range t.data {
		for i, elem := range row {
			line[i] = fmt.Sprintf("%v", elem)
		}

		if err = w.Write(line); err != nil {
			log.Fatalf("error exporting tracker: %v", err)
		}
	}

	// write to the file
	w.Flush()
}
