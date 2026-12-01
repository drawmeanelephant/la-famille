// Runs against the generated fixture in navigation_test.go.
(function check() {
  const get = (id) => document.getElementById('kgx-' + id);
  const nodes = () => [...document.querySelectorAll('.kgx-node')];
  const active = () => document.querySelector('.kgx-node[tabindex="0"]');
  function assert(condition, message) {
    if (!condition) throw new Error(message);
  }
  function key(el, name) {
    el.dispatchEvent(new KeyboardEvent('keydown', {key: name, bubbles: true, cancelable: true}));
  }
  if (!active()) { setTimeout(check, 20); return; }
  try {
    assert(nodes().length === 3, 'dense overview should contain three connected pages');
    assert(get('starting-pages').querySelectorAll('a').length === 2, 'two rendered starting pages');
    assert(get('toggle-unlinked').textContent.includes('27'), 'unlinked count');
    get('toggle-unlinked').click();
    assert(nodes().length === 30, 'unlinked toggle reveals all pages');
    get('toggle-unlinked').click();
    const input = get('search-input');
    input.value = 'impossible query';
    input.dispatchEvent(new Event('input'));
    assert(get('search-feedback')?.textContent.includes('No pages match'), 'search reports no matches');
    input.value = 'guide';
    input.dispatchEvent(new Event('input'));
    assert(!get('search-feedback').textContent, 'search feedback clears when results return');
    assert(get('suggestions').children.length === 20, 'suggestion cap');
    assert(get('suggestions').firstElementChild.dataset.suggest === 'z-guide', 'exact match precedes broader results');
    key(input, 'Enter');
    assert(active().dataset.id === 'z-guide', 'selected unlinked page remains visible');
    get('return-map').click();
    assert(document.activeElement === active(), 'return to selected page');
    get('detail-close').click();
    get('starting-pages').querySelector('[data-node-link="index"]').click();
    get('toggle-focus-mode').click();
    const edges = [...get('edges').children];
    assert(edges.length === 3 && edges.every(e => e.hasAttribute('marker-end')), 'three directed incident links');
    assert(nodes().length === 3, 'reciprocal page occurs once');
    get('return-map').click();
    key(active(), 'ArrowRight');
    assert(document.activeElement.dataset.id === 'missing', 'right arrow reaches outgoing page');
    key(active(), ' ');
    assert(document.activeElement.dataset.id === 'missing' && active().matches('.selected'), 'Space retains node focus across redraw');
    assert(nodes().filter(n => n.tabIndex === 0).length === 1, 'single page Tab stop');
    document.body.dataset.navigationResult = 'passed';
  } catch (error) {
    document.body.dataset.navigationResult = error.message;
  }
})();
