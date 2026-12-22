import { beforeEach, vi } from "vitest";

/** Newer Node versions define an unusable global `localStorage` that hides the one of happy-dom. */
class MemoryStorage {
  private entries = new Map<string, string>();
  get length() {
    return this.entries.size;
  }
  key(index: number) {
    return [...this.entries.keys()][index] ?? null;
  }
  getItem(key: string) {
    return this.entries.get(key) ?? null;
  }
  setItem(key: string, value: string) {
    this.entries.set(key, String(value));
  }
  removeItem(key: string) {
    this.entries.delete(key);
  }
  clear() {
    this.entries.clear();
  }
}

beforeEach(() => {
  if (typeof window !== "undefined") vi.stubGlobal("localStorage", new MemoryStorage());
});
