package config

import (
	"strings"
	"testing"
	"time"
)

func setBaseEnv(t *testing.T) {
	t.Helper()
	t.Setenv("SERVER_PORT", "8080")
	t.Setenv("JWT_SECRET", strings.Repeat("s", 32))
	t.Setenv("CLASSIFIER_ADDR", "http://127.0.0.1:9000")
	t.Setenv("CLASSIFIER_TIMEOUT", "")
	t.Setenv("NSFW_THRESHOLD", "")
}

func TestClassifierConfigDefaults(t *testing.T) {
	setBaseEnv(t)
	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() unexpected error: %v", err)
	}
	if cfg.ClassifierAddr != "http://127.0.0.1:9000" {
		t.Errorf("ClassifierAddr = %q", cfg.ClassifierAddr)
	}
	if cfg.ClassifierTimeout != 5*time.Second {
		t.Errorf("ClassifierTimeout = %v, want 5s", cfg.ClassifierTimeout)
	}
	if cfg.NSFWThreshold != 0.85 {
		t.Errorf("NSFWThreshold = %v, want 0.85", cfg.NSFWThreshold)
	}
}

func TestClassifierConfigValidation(t *testing.T) {
	t.Run("missing CLASSIFIER_ADDR", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("CLASSIFIER_ADDR", "")
		_, err := Load()
		if err == nil || !strings.Contains(err.Error(), "CLASSIFIER_ADDR") {
			t.Fatalf("err = %v, want error naming CLASSIFIER_ADDR", err)
		}
	})

	t.Run("out of range threshold", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("NSFW_THRESHOLD", "1.5")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for NSFW_THRESHOLD > 1")
		}
	})

	t.Run("non-positive timeout", func(t *testing.T) {
		setBaseEnv(t)
		t.Setenv("CLASSIFIER_TIMEOUT", "0")
		if _, err := Load(); err == nil {
			t.Fatal("expected error for CLASSIFIER_TIMEOUT <= 0")
		}
	})
}
