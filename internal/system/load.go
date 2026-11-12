package system

// Load average: the System card shows the kernel's three run-queue averages. The
// file is read on card open and on the shared 2 s tick only while that card is
// open, so nothing reads /proc/loadavg while the card is closed.

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
)

// ReadLoadAverage reads the kernel load average on demand.
func ReadLoadAverage() (LoadAverage, error) {
	file, err := os.Open(procLoadPath)
	if err != nil {
		return LoadAverage{}, err
	}
	defer file.Close()
	return parseLoadAverage(file)
}

func parseLoadAverage(r io.Reader) (LoadAverage, error) {
	scanner := bufio.NewScanner(r)
	if !scanner.Scan() {
		if err := scanner.Err(); err != nil {
			return LoadAverage{}, err
		}
		return LoadAverage{}, errors.New("empty loadavg")
	}
	fields := strings.Fields(scanner.Text())
	if len(fields) < 3 {
		return LoadAverage{}, fmt.Errorf("loadavg has %d fields", len(fields))
	}
	values := make([]float64, 3)
	for index := range values {
		value, err := strconv.ParseFloat(fields[index], 64)
		if err != nil {
			return LoadAverage{}, fmt.Errorf("loadavg field %d: %w", index, err)
		}
		values[index] = value
	}
	return LoadAverage{One: values[0], Five: values[1], Fifteen: values[2]}, nil
}
