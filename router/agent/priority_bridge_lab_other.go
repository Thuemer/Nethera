//go:build !linux

package main

import "errors"

func runPriorityBridgeLab() (map[string]any, error) {
	return nil, errors.New("bridge packet lab requires Linux")
}
