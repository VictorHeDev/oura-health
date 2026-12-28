package main

import (
	"reflect"
	"testing"
)

func TestSelectResources(t *testing.T) {
	tests := []struct {
		name     string
		resource string
		all      bool
		want     []string
		wantErr  bool
	}{
		{name: "one resource", resource: "sleep", want: []string{"sleep"}},
		{
			name: "all",
			all:  true,
			want: []string{"daily_sleep", "daily_activity", "daily_readiness", "sleep"},
		},
		{name: "missing", wantErr: true},
		{name: "unknown", resource: "unknown", wantErr: true},
		{name: "both", resource: "sleep", all: true, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := selectResources(tt.resource, tt.all)
			if (err != nil) != tt.wantErr {
				t.Fatalf("selectResources() error = %v, want error %t", err, tt.wantErr)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("selectResources() = %v, want %v", got, tt.want)
			}
		})
	}
}
