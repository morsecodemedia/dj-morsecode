package main

import (
	"fmt"
	"strconv"
	"strings"
)

func reviewedQueueNumbers(value string, limit int) ([]int, error) {
	fields := strings.Fields(strings.ReplaceAll(value, ",", " "))
	if len(fields) == 0 {
		return nil, fmt.Errorf("choose at least one listed number")
	}
	seen := make(map[int]bool, len(fields))
	var numbers []int
	for _, field := range fields {
		n, err := strconv.Atoi(field)
		if err != nil || n < 1 || n > limit || seen[n] {
			return nil, fmt.Errorf("choose distinct listed numbers from 1 to %d", limit)
		}
		seen[n] = true
		numbers = append(numbers, n)
	}
	return numbers, nil
}
