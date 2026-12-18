package alerts

import (
	"testing"
	"time"

	"github.com/aadityya4real/sentinel/backend/internal/agent"
)

func pointer[T any](value T) *T { return &value }

func TestEvaluator_CPUAlerts(t *testing.T) {
	eval, err := NewEvaluator(DefaultThresholds())
	if err != nil {
		t.Fatalf("unexpected NewEvaluator error: %v", err)
	}

	tests := []struct {
		name         string
		cpuPercent   float64
		wantAlert    bool
		wantSeverity Severity
		wantKind     Kind
	}{
		{
			name:         "CPU critical triggered at 90%",
			cpuPercent:   90.0,
			wantAlert:    true,
			wantSeverity: SeverityCritical,
			wantKind:     KindCPU,
		},
		{
			name:         "CPU critical triggered above 90%",
			cpuPercent:   95.5,
			wantAlert:    true,
			wantSeverity: SeverityCritical,
			wantKind:     KindCPU,
		},
		{
			name:         "CPU warning triggered at 75%",
			cpuPercent:   75.0,
			wantAlert:    true,
			wantSeverity: SeverityWarning,
			wantKind:     KindCPU,
		},
		{
			name:         "CPU warning triggered between 75% and 90%",
			cpuPercent:   85.0,
			wantAlert:    true,
			wantSeverity: SeverityWarning,
			wantKind:     KindCPU,
		},
		{
			name:       "CPU no alert below 75%",
			cpuPercent: 74.9,
			wantAlert:  false,
		},
		{
			name:       "CPU no alert at 0%",
			cpuPercent: 0.0,
			wantAlert:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := agent.Metrics{
				Hostname:        "node-test",
				CPUUsagePercent: pointer(tt.cpuPercent),
				Timestamp:       time.Now(),
			}
			alerts := eval.Evaluate(m)
			if !tt.wantAlert {
				if len(alerts) != 0 {
					t.Fatalf("got %d alerts, want 0: %+v", len(alerts), alerts)
				}
				return
			}

			if len(alerts) != 1 {
				t.Fatalf("got %d alerts, want 1: %+v", len(alerts), alerts)
			}
			alert := alerts[0]
			if alert.Kind != tt.wantKind {
				t.Errorf("alert.Kind = %v, want %v", alert.Kind, tt.wantKind)
			}
			if alert.Severity != tt.wantSeverity {
				t.Errorf("alert.Severity = %v, want %v", alert.Severity, tt.wantSeverity)
			}
			if alert.Hostname != "node-test" {
				t.Errorf("alert.Hostname = %v, want node-test", alert.Hostname)
			}
			if alert.MetricValue != tt.cpuPercent {
				t.Errorf("alert.MetricValue = %v, want %v", alert.MetricValue, tt.cpuPercent)
			}
		})
	}
}

func TestEvaluator_MemoryAlerts(t *testing.T) {
	eval, err := NewEvaluator(DefaultThresholds())
	if err != nil {
		t.Fatalf("unexpected NewEvaluator error: %v", err)
	}

	tests := []struct {
		name         string
		memPercent   float64
		wantAlert    bool
		wantSeverity Severity
		wantKind     Kind
	}{
		{
			name:         "Memory critical triggered at 95%",
			memPercent:   95.0,
			wantAlert:    true,
			wantSeverity: SeverityCritical,
			wantKind:     KindMemory,
		},
		{
			name:         "Memory critical triggered above 95%",
			memPercent:   98.0,
			wantAlert:    true,
			wantSeverity: SeverityCritical,
			wantKind:     KindMemory,
		},
		{
			name:         "Memory warning triggered at 80%",
			memPercent:   80.0,
			wantAlert:    true,
			wantSeverity: SeverityWarning,
			wantKind:     KindMemory,
		},
		{
			name:         "Memory warning between 80% and 95%",
			memPercent:   85.5,
			wantAlert:    true,
			wantSeverity: SeverityWarning,
			wantKind:     KindMemory,
		},
		{
			name:       "Memory no alert below 80%",
			memPercent: 79.9,
			wantAlert:  false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			m := agent.Metrics{
				Hostname: "node-test",
				Memory: &agent.MemoryUsage{
					UsedPercent: tt.memPercent,
				},
				Timestamp: time.Now(),
			}
			alerts := eval.Evaluate(m)
			if !tt.wantAlert {
				if len(alerts) != 0 {
					t.Fatalf("got %d alerts, want 0: %+v", len(alerts), alerts)
				}
				return
			}

			if len(alerts) != 1 {
				t.Fatalf("got %d alerts, want 1: %+v", len(alerts), alerts)
			}
			alert := alerts[0]
			if alert.Kind != tt.wantKind {
				t.Errorf("alert.Kind = %v, want %v", alert.Kind, tt.wantKind)
			}
			if alert.Severity != tt.wantSeverity {
				t.Errorf("alert.Severity = %v, want %v", alert.Severity, tt.wantSeverity)
			}
			if alert.Hostname != "node-test" {
				t.Errorf("alert.Hostname = %v, want node-test", alert.Hostname)
			}
			if alert.MetricValue != tt.memPercent {
				t.Errorf("alert.MetricValue = %v, want %v", alert.MetricValue, tt.memPercent)
			}
		})
	}
}

func TestEvaluatorSkipsUnavailableCPUAndMemory(t *testing.T) {
	eval, err := NewEvaluator(DefaultThresholds())
	if err != nil {
		t.Fatal(err)
	}
	validCPU := 0.0
	validMemory := &agent.MemoryUsage{UsedPercent: 0}
	for _, test := range []struct {
		name string
		cpu  *float64
		mem  *agent.MemoryUsage
	}{
		{name: "CPU unavailable, memory valid", mem: validMemory},
		{name: "memory unavailable, CPU valid", cpu: &validCPU},
		{name: "both unavailable"},
	} {
		t.Run(test.name, func(t *testing.T) {
			alerts := eval.Evaluate(agent.Metrics{Hostname: "partial-host", CPUUsagePercent: test.cpu, Memory: test.mem})
			if len(alerts) != 0 {
				t.Fatalf("missing readings triggered alerts: %+v", alerts)
			}
		})
	}
}

func TestEvaluator_DiskAlerts(t *testing.T) {
	eval, err := NewEvaluator(DefaultThresholds())
	if err != nil {
		t.Fatalf("unexpected NewEvaluator error: %v", err)
	}

	t.Run("Disk warning and critical per path", func(t *testing.T) {
		m := agent.Metrics{
			Hostname: "disk-node",
			Disks: []agent.DiskUsage{
				{
					Path:        "/",
					UsedPercent: 82.0,
				},
				{
					Path:        "/var",
					UsedPercent: 96.0,
				},
				{
					Path:        "/tmp",
					UsedPercent: 50.0,
				},
			},
		}

		alerts := eval.Evaluate(m)
		if len(alerts) != 2 {
			t.Fatalf("got %d alerts, want 2: %+v", len(alerts), alerts)
		}

		alertMap := make(map[string]NewAlert)
		for _, a := range alerts {
			alertMap[a.Path] = a
		}

		rootAlert, ok := alertMap["/"]
		if !ok {
			t.Fatal("missing alert for /")
		}
		if rootAlert.Kind != KindDisk || rootAlert.Severity != SeverityWarning {
			t.Errorf("unexpected root alert: %+v", rootAlert)
		}

		varAlert, ok := alertMap["/var"]
		if !ok {
			t.Fatal("missing alert for /var")
		}
		if varAlert.Kind != KindDisk || varAlert.Severity != SeverityCritical {
			t.Errorf("unexpected var alert: %+v", varAlert)
		}
	})

	t.Run("Multiple disks produce multiple alerts", func(t *testing.T) {
		m := agent.Metrics{
			Hostname: "multi-disk-node",
			Disks: []agent.DiskUsage{
				{Path: "/data1", UsedPercent: 91.0},
				{Path: "/data2", UsedPercent: 97.0},
				{Path: "/data3", UsedPercent: 88.0},
			},
		}

		alerts := eval.Evaluate(m)
		if len(alerts) != 3 {
			t.Fatalf("got %d alerts, want 3: %+v", len(alerts), alerts)
		}

		paths := map[string]bool{}
		for _, a := range alerts {
			paths[a.Path] = true
			if a.Kind != KindDisk {
				t.Errorf("expected KindDisk, got %v", a.Kind)
			}
		}
		if !paths["/data1"] || !paths["/data2"] || !paths["/data3"] {
			t.Errorf("missing alerts for expected paths: %+v", paths)
		}
	})
}

func TestThresholds_Validate(t *testing.T) {
	tests := []struct {
		name       string
		thresholds Thresholds
		wantErr    bool
	}{
		{
			name:       "valid default thresholds",
			thresholds: DefaultThresholds(),
			wantErr:    false,
		},
		{
			name: "CPU warning zero or negative",
			thresholds: Thresholds{
				CPUWarning:     0,
				CPUCritical:    90,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "CPU warning over 100",
			thresholds: Thresholds{
				CPUWarning:     101,
				CPUCritical:    105,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "CPU critical over 100",
			thresholds: Thresholds{
				CPUWarning:     75,
				CPUCritical:    101,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "CPU warning equal to critical",
			thresholds: Thresholds{
				CPUWarning:     90,
				CPUCritical:    90,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "CPU warning greater than critical",
			thresholds: Thresholds{
				CPUWarning:     95,
				CPUCritical:    90,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "Memory warning zero",
			thresholds: Thresholds{
				CPUWarning:     75,
				CPUCritical:    90,
				MemoryWarning:  0,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "Memory warning >= critical",
			thresholds: Thresholds{
				CPUWarning:     75,
				CPUCritical:    90,
				MemoryWarning:  95,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "Disk warning >= critical",
			thresholds: Thresholds{
				CPUWarning:     75,
				CPUCritical:    90,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    95,
				DiskCritical:   95,
			},
			wantErr: true,
		},
		{
			name: "Disk critical negative",
			thresholds: Thresholds{
				CPUWarning:     75,
				CPUCritical:    90,
				MemoryWarning:  80,
				MemoryCritical: 95,
				DiskWarning:    80,
				DiskCritical:   -5,
			},
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.thresholds.Validate()
			if (err != nil) != tt.wantErr {
				t.Errorf("Thresholds.Validate() error = %v, wantErr %v", err, tt.wantErr)
			}
		})
	}

	t.Run("NewEvaluator rejects invalid thresholds", func(t *testing.T) {
		badThresholds := DefaultThresholds()
		badThresholds.CPUWarning = 99
		badThresholds.CPUCritical = 50
		_, err := NewEvaluator(badThresholds)
		if err == nil {
			t.Error("NewEvaluator expected error for bad thresholds, got nil")
		}
	})
}

func TestParseSeverityAndParseKind(t *testing.T) {
	t.Run("ParseSeverity round-trips and cases", func(t *testing.T) {
		tests := []struct {
			input   string
			want    Severity
			wantErr bool
		}{
			{"info", SeverityInfo, false},
			{"INFO", SeverityInfo, false},
			{" Info ", SeverityInfo, false},
			{"warning", SeverityWarning, false},
			{"WARNING", SeverityWarning, false},
			{" critical ", SeverityCritical, false},
			{"CRITICAL", SeverityCritical, false},
			{"unknown", "", true},
			{"", "", true},
			{"fatal", "", true},
		}

		for _, tt := range tests {
			t.Run(tt.input, func(t *testing.T) {
				got, err := ParseSeverity(tt.input)
				if (err != nil) != tt.wantErr {
					t.Errorf("ParseSeverity(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
					return
				}
				if got != tt.want {
					t.Errorf("ParseSeverity(%q) = %v, want %v", tt.input, got, tt.want)
				}
			})
		}
	})

	t.Run("ParseKind round-trips and cases", func(t *testing.T) {
		tests := []struct {
			input   string
			want    Kind
			wantErr bool
		}{
			{"cpu", KindCPU, false},
			{"CPU", KindCPU, false},
			{" cpu ", KindCPU, false},
			{"memory", KindMemory, false},
			{"MEMORY", KindMemory, false},
			{" memory ", KindMemory, false},
			{"disk", KindDisk, false},
			{"DISK", KindDisk, false},
			{" disk ", KindDisk, false},
			{"network", "", true},
			{"", "", true},
			{"other", "", true},
		}

		for _, tt := range tests {
			t.Run(tt.input, func(t *testing.T) {
				got, err := ParseKind(tt.input)
				if (err != nil) != tt.wantErr {
					t.Errorf("ParseKind(%q) error = %v, wantErr %v", tt.input, err, tt.wantErr)
					return
				}
				if got != tt.want {
					t.Errorf("ParseKind(%q) = %v, want %v", tt.input, got, tt.want)
				}
			})
		}
	})
}
