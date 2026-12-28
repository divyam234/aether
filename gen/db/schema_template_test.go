package db

import (
	"strings"
	"testing"
)

func TestRenderSchema(t *testing.T) {
	if err := ConfigureSchema("tenant_alpha"); err != nil {
		t.Fatalf("configure schema: %v", err)
	}
	t.Cleanup(func() { _ = ConfigureSchema(DefaultSchema) })

	query := "SELECT * FROM " + schemaTemplateMarker + "media_items JOIN " + schemaTemplateMarker + "media_embeddings ON true"
	rendered := RenderSchema(query)
	if strings.Contains(rendered, schemaTemplateMarker) {
		t.Fatalf("rendered query still contains marker: %s", rendered)
	}
	if want := `"tenant_alpha".media_items`; !strings.Contains(rendered, want) {
		t.Fatalf("rendered query %q does not contain %q", rendered, want)
	}
	if want := `"tenant_alpha".media_embeddings`; !strings.Contains(rendered, want) {
		t.Fatalf("rendered query %q does not contain %q", rendered, want)
	}
}

func TestConfigureSchemaRejectsInvalidIdentifier(t *testing.T) {
	if err := ConfigureSchema("tenant-alpha"); err == nil {
		t.Fatal("expected invalid schema to fail")
	}
}
