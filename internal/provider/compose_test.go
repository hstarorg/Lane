package provider

import "testing"

func TestParseComposePSJSON(t *testing.T) {
	ndjson := []byte(`
{"Name":"prj-abc12345-api-1","Service":"api","Image":"nginx:1.27-alpine","State":"running","Health":"healthy","Status":"Up 10 minutes (healthy)","Publishers":[{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"},{"URL":"0.0.0.0","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"},{"URL":"::","TargetPort":80,"PublishedPort":8080,"Protocol":"tcp"}]}
{"Name":"prj-abc12345-redis-1","Service":"redis","Image":"redis:7.4-alpine","State":"running","Health":"","Status":"Up 10 minutes","Publishers":[{"URL":"","TargetPort":6379,"PublishedPort":0,"Protocol":"tcp"}]}
`)
	services, err := ParseComposePSJSON(ndjson)
	if err != nil {
		t.Fatalf("ParseComposePSJSON ndjson: %v", err)
	}
	if len(services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(services))
	}
	if services[0].Name != "api" || services[0].Health != "healthy" || len(services[0].Ports) != 2 {
		t.Fatalf("expected both ipv4 and ipv6 api ports, got %+v", services[0])
	}
	if services[0].Ports[0].HostIP != "0.0.0.0" || services[0].Ports[0].PublishedPort != 8080 || services[0].Ports[0].TargetPort != 80 {
		t.Fatalf("unexpected ipv4 port mapping: %+v", services[0].Ports[0])
	}
	if services[0].Ports[1].HostIP != "::" || services[0].Ports[1].PublishedPort != 8080 || services[0].Ports[1].TargetPort != 80 {
		t.Fatalf("unexpected ipv6 port mapping: %+v", services[0].Ports[1])
	}

	arr := []byte(`[{"Name":"c1","Service":"web","Image":"caddy:2","State":"exited","Status":"Exited (0) 2m ago","Publishers":[]}]`)
	services, err = ParseComposePSJSON(arr)
	if err != nil || len(services) != 1 || services[0].Name != "web" {
		t.Fatalf("ParseComposePSJSON array = %+v, err=%v", services, err)
	}
}
