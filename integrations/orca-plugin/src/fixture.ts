import type { StatusDoc } from './status'

export const status: StatusDoc = {
  "schema_version": 1,
  "generated_at": "2026-11-25T21:56:32.408181267Z",
  "profile": "burn-expiring-first",
  "watch_running": true,
  "providers": [
    {
      "id": "agy",
      "harness": "antigravity-agy",
      "pool": "google-antigravity",
      "state": "AVAILABLE",
      "active_jobs": 0,
      "max_concurrent": 1,
      "job_burn": {
        "5h": {
          "pct_per_hour": 41.19671504973738,
          "duration_min": 33.919488901933335,
          "samples": 1
        },
        "weekly": {
          "pct_per_hour": 10.815669434748857,
          "duration_min": 33.919488901933335,
          "samples": 1
        }
      },
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 0,
          "resets_at": "2026-11-26T02:55:06Z",
          "resets_in_seconds": 17913,
          "confidence": "exact",
          "burn_ready_in_seconds": 1800
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 29.807692766189575,
          "resets_at": "2026-12-02T02:19:18Z",
          "resets_in_seconds": 534165,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 0.8569285918301432,
            "time_to_empty_seconds": 294796,
            "time_to_reset_seconds": 534166,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "claude",
      "harness": "claude-code",
      "pool": "claude-max",
      "state": "AVAILABLE",
      "active_jobs": 4,
      "max_concurrent": 0,
      "job_burn": {
        "weekly": {
          "pct_per_hour": 0.9981757802095551,
          "duration_min": 23.152458705775,
          "samples": 10
        }
      },
      "windows": [
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 6,
          "resets_at": "2026-12-02T02:00:00.194673Z",
          "resets_in_seconds": 533007,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 3.2487182108233417,
            "time_to_empty_seconds": 104079,
            "time_to_reset_seconds": 533008,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "claude-69716dc7",
      "harness": "claude-code",
      "pool": "claude-max-69716dc7",
      "state": "AVAILABLE",
      "active_jobs": 0,
      "max_concurrent": 0,
      "job_burn": {
        "5h": {
          "pct_per_hour": 12.10211364262307,
          "duration_min": 16.515992539733332,
          "samples": 17
        },
        "weekly": {
          "pct_per_hour": 1.508316019727767,
          "duration_min": 16.515992539733332,
          "samples": 17
        }
      },
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 16,
          "resets_at": "2026-11-26T01:00:00.231112Z",
          "resets_in_seconds": 11007,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 7.211891147180635,
            "time_to_empty_seconds": 41845,
            "time_to_reset_seconds": 11008,
            "perishable_waste_risk": 0,
            "empties_before_reset": false
          }
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 49,
          "resets_at": "2026-12-01T04:00:00.231131Z",
          "resets_in_seconds": 453807,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 1.153020089075466,
            "time_to_empty_seconds": 159149,
            "time_to_reset_seconds": 453808,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "kimi-native",
      "harness": "kimi-native",
      "pool": "kimi-code",
      "state": "DISABLED",
      "active_jobs": 0,
      "max_concurrent": 2,
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 63.9,
          "resets_at": "2026-11-25T23:17:28Z",
          "resets_in_seconds": 4855,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 8.086926198566813,
            "time_to_empty_seconds": 15985,
            "time_to_reset_seconds": 4856,
            "perishable_waste_risk": 0,
            "empties_before_reset": false
          }
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 64.79,
          "resets_at": "2026-11-30T12:17:28Z",
          "resets_in_seconds": 397255,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 3.148767409888502,
            "time_to_empty_seconds": 40170,
            "time_to_reset_seconds": 397256,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "opencode-glm-strong",
      "harness": "opencode",
      "pool": "zai-coding-plan",
      "state": "EXHAUSTED",
      "active_jobs": 0,
      "max_concurrent": 2,
      "job_burn": {
        "5h": {
          "pct_per_hour": 248.92055530399608,
          "duration_min": 13.471461983416667,
          "samples": 2
        },
        "weekly": {
          "pct_per_hour": 49.20522619674026,
          "duration_min": 13.471461983416667,
          "samples": 2
        }
      },
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 100,
          "resets_at": "2026-11-25T23:21:50.898Z",
          "resets_in_seconds": 5118,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 8.31586767684303,
            "time_to_empty_seconds": 0,
            "time_to_reset_seconds": 5118,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 26,
          "resets_at": "2026-11-30T13:27:27.983Z",
          "resets_in_seconds": 401455,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 1.6345163826644988,
            "time_to_empty_seconds": 162899,
            "time_to_reset_seconds": 401456,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "opencode-glm-worker",
      "harness": "opencode",
      "pool": "zai-coding-plan",
      "state": "EXHAUSTED",
      "active_jobs": 0,
      "max_concurrent": 2,
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 100,
          "resets_at": "2026-11-25T23:21:50.898Z",
          "resets_in_seconds": 5118,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 8.31586767684303,
            "time_to_empty_seconds": 0,
            "time_to_reset_seconds": 5118,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 26,
          "resets_at": "2026-11-30T13:27:27.983Z",
          "resets_in_seconds": 401455,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 1.6345163826644988,
            "time_to_empty_seconds": 162899,
            "time_to_reset_seconds": 401456,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "opencode-kimi-fast",
      "harness": "opencode",
      "pool": "kimi-code",
      "state": "AVAILABLE",
      "active_jobs": 0,
      "max_concurrent": 2,
      "job_burn": {
        "5h": {
          "pct_per_hour": 32.18198545793784,
          "duration_min": 23.3281752184,
          "samples": 1
        },
        "weekly": {
          "pct_per_hour": 12.849634686582338,
          "duration_min": 23.3281752184,
          "samples": 1
        }
      },
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 63.9,
          "resets_at": "2026-11-25T23:17:28Z",
          "resets_in_seconds": 4855,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 8.086926198566813,
            "time_to_empty_seconds": 15985,
            "time_to_reset_seconds": 4856,
            "perishable_waste_risk": 0,
            "empties_before_reset": false
          }
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 64.79,
          "resets_at": "2026-11-30T12:17:28Z",
          "resets_in_seconds": 397255,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 3.148767409888502,
            "time_to_empty_seconds": 40170,
            "time_to_reset_seconds": 397256,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    },
    {
      "id": "opencode-kimi-worker",
      "harness": "opencode",
      "pool": "kimi-code",
      "state": "AVAILABLE",
      "active_jobs": 0,
      "max_concurrent": 2,
      "job_burn": {
        "5h": {
          "pct_per_hour": 21.034855762881623,
          "duration_min": 24.242552954925003,
          "samples": 12
        },
        "weekly": {
          "pct_per_hour": 8.420250069366327,
          "duration_min": 24.242552954925003,
          "samples": 12
        }
      },
      "windows": [
        {
          "name": "5h",
          "kind": "rolling",
          "used_pct": 63.9,
          "resets_at": "2026-11-25T23:17:28Z",
          "resets_in_seconds": 4855,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 8.086926198566813,
            "time_to_empty_seconds": 15985,
            "time_to_reset_seconds": 4856,
            "perishable_waste_risk": 0,
            "empties_before_reset": false
          }
        },
        {
          "name": "weekly",
          "kind": "fixed_reset",
          "used_pct": 64.79,
          "resets_at": "2026-11-30T12:17:28Z",
          "resets_in_seconds": 397255,
          "confidence": "exact",
          "forecast": {
            "pct_per_hour": 3.148767409888502,
            "time_to_empty_seconds": 40170,
            "time_to_reset_seconds": 397256,
            "perishable_waste_risk": 0,
            "empties_before_reset": true
          }
        }
      ]
    }
  ],
  "jobs": {
    "RUNNING": 4
  },
  "backlog_jobs": {},
  "job_list": [
    {
      "id": "job_01M8A9BGMKQ1KPF11F6CHCTG5V",
      "name": "api-contract",
      "state": "RUNNING",
      "provider": "claude",
      "worktree": "/home/dev/wt/api-contract",
      "terminal_handle": "orca:term_3997d91f-5208-4798-a440-ffdc809db6f1",
      "backlog": false,
      "failover_count": 0,
      "created_at": "2026-11-25T21:21:28.733655692Z",
      "updated_at": "2026-11-25T21:21:32.9498563Z"
    },
    {
      "id": "job_01M8A9BJMSN0KY1YRBX1R9JA1M",
      "name": "remote-shell",
      "state": "RUNNING",
      "provider": "claude",
      "worktree": "/home/dev/wt/remote-shell",
      "terminal_handle": "orca:term_eca1acb9-ef13-4148-ad21-e98b8a799465",
      "backlog": false,
      "failover_count": 0,
      "created_at": "2026-11-25T21:21:30.783850907Z",
      "updated_at": "2026-11-25T21:21:34.951744779Z"
    },
    {
      "id": "job_01M8A9JCG08F18QQFSXW9WDVBK",
      "name": "flaky-tests",
      "state": "RUNNING",
      "provider": "claude",
      "worktree": "/home/dev/wt/flaky-tests",
      "terminal_handle": "orca:term_fe9284e3-34af-4e5a-a6b4-8b9f862b1945",
      "backlog": false,
      "failover_count": 0,
      "created_at": "2026-11-25T21:25:13.864021115Z",
      "updated_at": "2026-11-25T21:25:20.95238251Z"
    },
    {
      "id": "job_01M8AAZP8X1YM74KN99XE4F1YG",
      "name": "orca-status-plugin",
      "state": "RUNNING",
      "provider": "claude",
      "worktree": "/home/dev/wt/orca-status-plugin",
      "terminal_handle": "orca:term_fda2a408-018a-4e99-ac46-0157a91cabba",
      "backlog": false,
      "failover_count": 0,
      "created_at": "2026-11-25T21:49:58.460042476Z",
      "updated_at": "2026-11-25T21:50:06.950568053Z"
    }
  ]
}
