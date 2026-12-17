import { describe, expect, it } from "vitest";
import { buildSmartRelationOptions, getSmartRelationLabel } from "../relationLabels";

describe("relationLabels", () => {
  it("returns localized outgoing and incoming smart labels in EN and DE", () => {
    expect(getSmartRelationLabel("OWNS_APP", "outgoing", "en-US")).toBe("Owns Application");
    expect(getSmartRelationLabel("OWNS_APP", "incoming", "en-US")).toBe("Owned by Team");
    expect(getSmartRelationLabel("OWNS_APP", "incoming", "de-DE")).toBe("Verantwortliches Team");
    expect(getSmartRelationLabel("CONTAINS_APPLICATION", "incoming", "de-DE")).toBe(
      "Teil von Produkt",
    );
  });

  it("builds bidirectional relation options filtered by current entity meta_type", () => {
    const metaRelations = [
      {
        key: "OWNS_APP",
        label: "Owns App",
        source_types: ["Team"],
        target_types: ["Application"],
        description: "",
      },
      {
        key: "IMPLEMENTS_SERVICE",
        label: "Implements Service",
        source_types: ["Application"],
        target_types: ["Service"],
        description: "",
      },
    ];

    const appOpts = buildSmartRelationOptions("Application", metaRelations, "en-US");
    expect(appOpts).toHaveLength(2);
    expect(appOpts.find((o) => o.id === "OWNS_APP:incoming")?.allowedOtherTypes).toEqual(["Team"]);
    expect(appOpts.find((o) => o.id === "IMPLEMENTS_SERVICE:outgoing")?.allowedOtherTypes).toEqual([
      "Service",
    ]);
  });
});
