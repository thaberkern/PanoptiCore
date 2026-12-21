# Quality Seal & Asset Ownership

To guarantee continuous data accuracy across large architecture landscapes, PanoptiCore provides first-class **Asset Ownership** and a periodic **Quality Seal** lifecycle for all assets from **`Application` upwards** (`Application`, `Product`, `Capability`, `Domain`).

## Asset Owner (`owner_user_id`)

On eligible Fact Sheets, assign a dedicated **Owner** using the searchable user picker (`display_name` / `email`).
- Complements `Team` ownership and `Subscriptions` (`Responsible`, `Accountable`, `Observer`).
- Satisfies the `meta:has_owner` governance predicate used in EAM KPIs.

## Quality Seal Lifecycle

```mermaid
stateDiagram-v2
  [*] --> unverified: Asset created / Owner cleared
  unverified --> valid: Owner or Admin confirms seal
  valid --> broken: Interval elapsed (now >= expires_at)
  valid --> valid: Owner re-confirms (extends expires_at)
  broken --> valid: Owner or Admin confirms seal
  valid --> unverified: Owner cleared (NULL)
```

| Status | Meaning |
| :--- | :--- |
| **`unverified`** | Newly created asset, never confirmed, or `owner_user_id` was cleared. |
| **`valid`** | Confirmed by the assigned Owner (or Admin override) and within the active confirmation interval. |
| **`broken`** | Confirmation interval expired without renewal. |

When a seal is `valid` and within **14 days** of expiration (`reminder_lead_days`), PanoptiCore displays an **Expiring Soon** warning badge.

## 14-Day Email Reminders

PanoptiCore's background scheduler checks seal expirations automatically and sends a **single reminder email** to the assigned Owner **14 days before expiration** (including a direct deep-link to the Fact Sheet).

## Confirming a Quality Seal

1. Open the Fact Sheet and review attributes, relations, and lifecycle status.
2. Click **Confirm Quality Seal** in the Quality Seal panel (available to the assigned `Owner` or an `Admin`).
![Quality Seal panel on the Fact Sheet overview](/images/fact-sheet-overview.png)
3. PanoptiCore records an immutable version snapshot in `component_versions` and resets the expiration timer.
