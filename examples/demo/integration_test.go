//go:build integration

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-kratos/kratos/v3/registry"

	"github.com/Craun718/yudao4go/contract"
	"github.com/Craun718/yudao4go/nacos"
)

func testNacosConfig() nacos.Config {
	return nacos.Config{Addr: nacosIntegrationAddr()}
}

func nacosIntegrationAddr() string {
	if addr := os.Getenv("NACOS_ADDR"); addr != "" {
		return addr
	}
	return "127.0.0.1:8848"
}

func TestDemoRegistersWithNacosAndServesRequests(t *testing.T) {
	cfg := appConfig{
		Server: serverConfig{Addr: "127.0.0.1:0", Version: "1.0.0", Tag: "it"},
		System: systemConfig{Endpoint: "http://127.0.0.1:48081"},
		Nacos:  testNacosConfig(),
	}
	validator := &recordingValidator{}
	srv := newHTTPServer(cfg, validator, permissionAlwaysAllowed())

	reg, err := nacos.NewRegistry(cfg.Nacos)
	if err != nil {
		t.Fatal(err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)

	httpSrv := httptest.NewUnstartedServer(srv)
	httpSrv.Start()
	defer httpSrv.Close()

	endpoint := fmt.Sprintf("http://%s", httpSrv.Listener.Addr().String())
	si := nacosServiceInstance(endpoint, cfg.Server.Version, cfg.Server.Tag)
	if err := reg.Register(ctx, si); err != nil {
		t.Fatalf("register: %v", err)
	}
	t.Cleanup(func() { _ = reg.Deregister(context.Background(), si) })

	found, err := reg.GetService(ctx, "demo-server.http")
	if err != nil || len(found) != 1 {
		t.Fatalf("discover: found=%d err=%v", len(found), err)
	}
	if found[0].Metadata[nacos.MetadataVersion] != cfg.Server.Version ||
		found[0].Metadata[nacos.MetadataTag] != cfg.Server.Tag {
		t.Fatalf("metadata=%+v", found[0].Metadata)
	}

	assertHTTPResult(t, httpSrv.URL+"/health", nil, `"ok"`)
	assertHTTPResult(t, httpSrv.URL+"/rpc-api/demo/ping?name=hello", nil,
		`{"logged":false,"name":"hello","tenantId":0,"userId":0}`)
	assertHTTPResult(t, httpSrv.URL+"/admin-api/demo/profile", testLoginHeader(t), "")
}

func nacosServiceInstance(endpoint, version, tag string) *registry.ServiceInstance {
	return &registry.ServiceInstance{
		ID:        "yudao-demo-it",
		Name:      "demo-server",
		Version:   version,
		Metadata:  nacos.InstanceMetadata(version, tag),
		Endpoints: []string{endpoint},
	}
}

func testLoginHeader(t *testing.T) map[string]string {
	raw, err := contract.EncodeLoginUserHeader(&contract.LoginUser{
		ID:       42,
		TenantID: 7,
		Info:     map[string]string{"nickname": "Demo"},
	})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]string{contract.HeaderLoginUser: raw}
}

func assertHTTPResult(t *testing.T, url string, headers map[string]string, wantData string) {
	t.Helper()
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := &http.Client{Timeout: 2 * time.Second}
	res, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()

	var result contract.CommonResult[json.RawMessage]
	if err := json.NewDecoder(res.Body).Decode(&result); err != nil {
		t.Fatal(err)
	}
	if res.StatusCode != http.StatusOK || result.Code != contract.Success.Code {
		t.Fatalf("status=%d result=%+v", res.StatusCode, result)
	}
	if wantData != "" && string(result.Data) != wantData {
		t.Fatalf("data=%s want=%s", result.Data, wantData)
	}
}
