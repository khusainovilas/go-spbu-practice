package docs

import "testing"

func TestSwaggerInfo(t *testing.T) {
	if SwaggerInfo.Title == "" || SwaggerInfo.SwaggerTemplate == "" {
		t.Fatal("swagger info is not initialized")
	}
}
