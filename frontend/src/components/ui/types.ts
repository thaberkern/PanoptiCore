/** Status colors shared by tags and status helpers (lifecycle, ADR, quality seal). */
export type StatusColor = "success" | "info" | "warning" | "danger" | "neutral";

export type ButtonVariant = "primary" | "secondary" | "ghost" | "danger";

/** Path data of a 24x24 stroke icon, see `assets/icons.ts`. */
export type IconPaths = readonly string[];
