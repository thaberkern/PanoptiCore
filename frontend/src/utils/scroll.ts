/** Centers an item in its horizontally scrolling row without moving the page. */
export function centerInRow(row: HTMLElement, item: HTMLElement) {
  const offset = item.getBoundingClientRect().left - row.getBoundingClientRect().left;
  row.scrollLeft += offset - (row.clientWidth - item.offsetWidth) / 2;
}
