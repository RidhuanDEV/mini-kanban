import "@testing-library/jest-dom/vitest";
import { afterEach, vi } from "vitest";

// jsdom has no modal dialogs. These keep the attribute that the browser sets.
HTMLDialogElement.prototype.showModal = function showModal() {
  this.open = true;
};
HTMLDialogElement.prototype.close = function close() {
  this.open = false;
  this.dispatchEvent(new Event("close"));
};
vi.stubGlobal("scrollTo", () => undefined);

afterEach(() => {
  localStorage.clear();
});
