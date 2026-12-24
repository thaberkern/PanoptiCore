import type { MetaRelationType } from "@/api/client";

export type RelationDirection = "outgoing" | "incoming";

export interface SmartRelationOption {
  id: string; // `${key}:${direction}`
  relationKey: string;
  direction: RelationDirection;
  label: string;
  allowedOtherTypes: string[];
}

interface LabelPair {
  en: { out: string; in: string };
  de: { out: string; in: string };
}

const SMART_LABELS: Record<string, LabelPair> = {
  OWNS_APP: {
    en: { out: "Owns Application", in: "Owned by Team" },
    de: { out: "Verantwortet Applikation", in: "Verantwortliches Team" },
  },
  BELONGS_TO_DOMAIN: {
    en: { out: "Belongs to Domain", in: "Contains Team / Application" },
    de: { out: "Gehört zu Domäne", in: "Enthält Team / Applikation" },
  },
  SUPPORTS_CAPABILITY: {
    en: { out: "Supports Capability", in: "Supported by Product" },
    de: { out: "Unterstützt Capability", in: "Unterstützt durch Produkt" },
  },
  CONTAINS_APPLICATION: {
    en: { out: "Contains Application", in: "Part of Product" },
    de: { out: "Enthält Applikation", in: "Teil von Produkt" },
  },
  IMPLEMENTS_SERVICE: {
    en: { out: "Implements Service", in: "Implemented by Application" },
    de: { out: "Implementiert Service", in: "Implementiert von Applikation" },
  },
  CONSUMES_SERVICE: {
    en: { out: "Consumes Service", in: "Consumed by Application" },
    de: { out: "Konsumiert Service", in: "Konsumiert von Applikation" },
  },
  DEPENDS_ON_APP: {
    en: { out: "Depends on Application", in: "Depended on by Application" },
    de: { out: "Hängt ab von Applikation", in: "Abhängige Applikation" },
  },
  OWNS_DATA: {
    en: { out: "Owns Data Object", in: "Owned by Application" },
    de: { out: "Besitzt Datenobjekt", in: "Verwaltet von Applikation" },
  },
  EXCHANGES_DATA: {
    en: { out: "Exchanges Data Object", in: "Exchanged via Service" },
    de: { out: "Tauscht Datenobjekt aus", in: "Ausgetauscht über Service" },
  },
  REALIZES_FUNCTION: {
    en: { out: "Realizes Capability / Function", in: "Realized by Service / App" },
    de: { out: "Realisiert Capability / Funktion", in: "Realisiert durch Service / App" },
  },
  PART_OF_CAPABILITY: {
    en: { out: "Child of Capability", in: "Has Sub-Capability" },
    de: { out: "Untergeordnet zu Capability", in: "Hat Sub-Capability" },
  },
  RUNS_ON: {
    en: { out: "Runs on Platform / IT Component", in: "Hosts Application" },
    de: { out: "Läuft auf Plattform / IT-Komponente", in: "Hostet Applikation" },
  },
  CONTAINS_COMPONENT: {
    en: { out: "Contains Component", in: "Part of Application" },
    de: { out: "Enthält Komponente", in: "Teil von Applikation" },
  },
  CONTAINS_MICROCOMPONENT: {
    en: { out: "Contains Micro Component", in: "Part of Component" },
    de: { out: "Enthält Mikrokomponente", in: "Teil von Komponente" },
  },
  IMPROVES_CAPABILITY: {
    en: { out: "Improves Capability", in: "Improved by Initiative" },
    de: { out: "Verbessert Capability", in: "Verbessert durch Initiative" },
  },
  DEPENDS_ON_INITIATIVE: {
    en: { out: "Depends on Initiative", in: "Depended on by Initiative" },
    de: { out: "Hängt ab von Initiative", in: "Abhängige Initiative" },
  },
};

export function getSmartRelationLabel(
  relationKey: string,
  direction: RelationDirection,
  locale: string,
  fallback?: string,
): string {
  const entry = SMART_LABELS[relationKey];
  if (!entry) return fallback || relationKey;
  const lang = locale.toLowerCase().startsWith("de") ? entry.de : entry.en;
  return direction === "outgoing" ? lang.out : lang.in;
}

export function buildSmartRelationOptions(
  currentType: string,
  metaRelationTypes: MetaRelationType[],
  locale: string,
): SmartRelationOption[] {
  const options: SmartRelationOption[] = [];

  for (const rt of metaRelationTypes) {
    if (rt.source_types.includes(currentType)) {
      options.push({
        id: `${rt.key}:outgoing`,
        relationKey: rt.key,
        direction: "outgoing",
        label: `→ ${getSmartRelationLabel(rt.key, "outgoing", locale, rt.label)}`,
        allowedOtherTypes: rt.target_types,
      });
    }
    if (rt.target_types.includes(currentType)) {
      options.push({
        id: `${rt.key}:incoming`,
        relationKey: rt.key,
        direction: "incoming",
        label: `← ${getSmartRelationLabel(rt.key, "incoming", locale, rt.label)}`,
        allowedOtherTypes: rt.source_types,
      });
    }
  }

  return options;
}
