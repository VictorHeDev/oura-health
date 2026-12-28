package main

import "fmt"

var supportedResources = [...]string{
	"daily_sleep",
	"daily_activity",
	"daily_readiness",
	"sleep",
}

func selectResources(resource string, all bool) ([]string, error) {
	if all && resource != "" {
		return nil, fmt.Errorf("cannot choose 1 resource and --all")
	}
	if all {
		return append([]string(nil), supportedResources[:]...), nil
	}
	if resource == "" {
		return nil, fmt.Errorf("provide a resource or --all")
	}
	for _, supported := range supportedResources {
		if resource == supported {
			return []string{resource}, nil
		}
	}
	return nil, fmt.Errorf("unsupported resource %q", resource)
}
