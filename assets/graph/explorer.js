/* Knowledge Graph Explorer — vanilla-JS controller. No external deps.
   Loads the data.json payload emitted next to this page and renders an
   interactive directed graph with search, filter toggles, focus mode,
   and keyboard accessibility.

   Link direction, node classification (rendered / raw / stub / orphan),
   display titles and public URLs are all resolved by the generator in
   internal/graphexplorer and arrive ready to render. This file deliberately
   does not re-derive any of them: doing that in two places is how the
   inbound and outbound lists drifted apart in the first place. */
(function () {
  'use strict';

  var NS = 'http://www.w3.org/2000/svg';
  var DATA_URL = 'data.json';

  var state = {
    data: null,
    nodes: [],
    nodeIndex: Object.create(null),
    edges: [],
    // Overridden from the payload; the generator owns the threshold.
    largeThreshold: 500,
    // Search-first mode for large sites: the visualization stays undrawn
    // until the reader picks a page, so opening the explorer never pays to
    // render thousands of nodes nobody asked to see.
    suppressed: false,
    selected: null,
    camera: null,
    activeNode: null,
    showUnlinked: true,
    overviewPositions: null,
    overviewStarted: false,
    fittedView: null,
    activeSuggestion: -1,
    palette: { w: 800, h: 600 },
    filter: {
      render: true, raw: true, stub: true, orphan: true,
      query: '', focus: false
    }
  };

  var els = {};

  function $(id) { return document.getElementById(id); }

  function init() {
    els.searchInput = $('kgx-search-input');
    els.suggestions = $('kgx-suggestions');
    els.searchFeedback = $('kgx-search-feedback');
    els.toggleRender = $('kgx-toggle-render');
    els.toggleRaw = $('kgx-toggle-raw');
    els.toggleStub = $('kgx-toggle-stub');
    els.toggleOrphan = $('kgx-toggle-orphan');
    els.toggleFocus = $('kgx-toggle-focus-mode');
    els.toggleUnlinked = $('kgx-toggle-unlinked');
    els.mobileSelection = $('kgx-mobile-selection');
    els.selectedTitle = $('kgx-selected-title');
    els.returnMap = $('kgx-return-map');
    els.startingPages = $('kgx-starting-pages');
    els.canvasWrap = $('kgx-canvas-wrap');
    els.svg = $('kgx-svg');
    els.controls = $('kgx-view-controls');
    els.viewHint = $('kgx-view-hint');
    els.zoomOut = $('kgx-zoom-out');
    els.zoomIn = $('kgx-zoom-in');
    els.fitView = $('kgx-fit-view');
    els.edgesLayer = $('kgx-edges');
    els.nodesLayer = $('kgx-nodes');
    els.detail = $('kgx-detail');
    els.detailsLink = $('kgx-details-link');
    els.detailClose = $('kgx-detail-close');
    els.detailEmpty = $('kgx-detail-empty');
    els.detailBody = $('kgx-detail-body');
    els.loading = $('kgx-loading');
    els.error = $('kgx-error');
    els.empty = $('kgx-empty');
    els.noResults = $('kgx-no-results');
    els.status = $('kgx-status');
    els.counts = $('kgx-counts');
    bindEvents();
    bindCamera();
    loadData();
  }

  function loadData() {
    show(els.loading);
    // The generator stamps the payload location onto <body>, so the path
    // stays owned by Go rather than duplicated as a constant here.
    var url = (document.body && document.body.getAttribute('data-graph-data')) || DATA_URL;
    fetchJSON(url)
      .then(function (data) {
        state.data = data || {};
        buildIndex();
        afterLoad();
      })
      .catch(function (err) { renderError(err); });
  }

  function fetchJSON(url) {
    return fetch(url, { credentials: 'same-origin', cache: 'no-cache' })
      .then(function (r) {
        if (!r.ok) throw new Error('Failed to fetch ' + url + ' (' + r.status + ')');
        return r.json();
      });
  }

  // The payload arrives fully resolved, so indexing only wires up the
  // per-node view state this controller mutates (position and visibility).
  function buildIndex() {
    var incoming = (state.data && state.data.nodes) || [];
    if (typeof state.data.large_site_threshold === 'number') {
      state.largeThreshold = state.data.large_site_threshold;
    }
    state.nodes = [];
    state.nodeIndex = Object.create(null);
    for (var i = 0; i < incoming.length; i++) {
      var n = incoming[i];
      if (!n || !n.id) continue;
      var node = {
        id: n.id,
        type: n.type || 'page',
        render: !!n.render,
        // "raw" means a real page carrying render:false. A missing-link stub
        // is also unrendered but is its own category, so the two filters do
        // not silently hide each other's nodes.
        raw: !n.render && !n.stub,
        stub: !!n.stub,
        orphan: !!n.orphan,
        title: n.title || n.id,
        tags: n.tags || [],
        categories: n.categories || [],
        author: n.author || '',
        date: n.date || '',
        word_count: n.word_count || 0,
        url: n.url || '',
        inbound: n.inbound || [],
        outbound: n.outbound || [],
        x: 0, y: 0, vx: 0, vy: 0
      };
      state.nodes.push(node);
      state.nodeIndex[node.id] = node;
    }
    var edges = (state.data && state.data.edges) || [];
    state.edges = [];
    for (var j = 0; j < edges.length; j++) {
      var e = edges[j];
      if (!e || e.length < 2) continue;
      if (!state.nodeIndex[e[0]] || !state.nodeIndex[e[1]]) continue;
      state.edges.push([e[0], e[1]]);
    }
  }

  function afterLoad() {
    hide(els.loading);
    if (!state.nodes.length) { show(els.empty); return; }
    var id = readQueryParam('node');
    state.selected = id && state.nodeIndex[id] ? id : null;
    state.filter.focus = focusFromURL(state.selected);
    state.suppressed = state.nodes.length >= state.largeThreshold && !state.selected;

    var hubs = state.nodes.filter(function (n) { return !isUnlinked(n); });
    hubs.sort(function (a, b) { return linkCount(b) - linkCount(a); });
    hubs.slice(0, 6).forEach(function (n) { n.hub = true; });

    state.hubs = hubs.filter(function (n) { return n.render && !n.stub; });
    var unlinked = state.nodes.length - hubs.length;
    if (hubs.length && unlinked > 12 && state.nodes.length > 24) {
      state.showUnlinked = false;
      els.toggleUnlinked.textContent = 'Unlinked pages (' + unlinked + ')';
      show(els.toggleUnlinked);
    }
    measureCanvas();
    reseedLayout();
    placeUnlinked();
    refreshSelection();
    if (document.activeElement === els.searchInput) showSuggestions();
  }

  function focusFromURL(id) {
    var param = readQueryParam('focus');
    return !!id && (param === 'true' || (param === null && state.nodes.length >= state.largeThreshold));
  }

  function linkCount(n) {
    return n.inbound.length + n.outbound.length;
  }

  function applyFilter() {
    var q = (state.filter.query || '').trim().toLowerCase();
    var parts = q ? q.split(/\s+/) : [];
    var f = state.filter;
    for (var i = 0; i < state.nodes.length; i++) {
      var n = state.nodes[i];
      var visible = true;
      if (!f.render && n.render && !n.stub) visible = false;
      if (!f.raw && n.raw) visible = false;
      if (!f.stub && n.stub) visible = false;
      if (!f.orphan && n.orphan) visible = false;
      n._matches = visible && (!q || matchQuery(n, parts));
      if (!q && !state.showUnlinked && isUnlinked(n) && n.id !== state.selected) visible = false;
      if (q && !(state.filter.focus && state.nodes.length >= state.largeThreshold)) visible = n._matches;
      n._visible = visible;
    }
    applyFocusMode();
  }

  // Focus mode composes with the existing filters: when on AND a node is
  // selected, hide every node that is not the selected node or one of its
  // 1-degree inbound/outbound neighbors. The detail panel + URL deep-link
  // remain unchanged. If nothing is selected the focus toggle is disabled.
  function applyFocusMode() {
    if (!state.filter.focus || !state.selected) return;
    var sel = state.nodeIndex[state.selected];
    if (!sel) return;
    var allowed = Object.create(null);
    allowed[sel.id] = true;
    for (var i = 0; i < sel.inbound.length; i++) allowed[sel.inbound[i]] = true;
    for (var j = 0; j < sel.outbound.length; j++) allowed[sel.outbound[j]] = true;
    for (var k = 0; k < state.nodes.length; k++) {
      var n = state.nodes[k];
      if (n._visible && !allowed[n.id]) n._visible = false;
    }
  }

  function arrangeView() {
    if (!state.filter.focus) {
      if (state.overviewPositions) {
        state.nodes.forEach(function (n, i) {
          n.x = state.overviewPositions[i][0];
          n.y = state.overviewPositions[i][1];
        });
        state.overviewPositions = null;
      }
      if (state.suppressed && state._layoutRaf) {
        stopLayout();
        state.overviewStarted = false;
      }
      if (!state.suppressed && !state.overviewStarted) {
        state.overviewStarted = true;
        startLayout();
      }
      return;
    }
    if (!state.overviewPositions) {
      if (state._layoutRaf) state.overviewStarted = false;
      stopLayout();
      state.overviewPositions = state.nodes.map(function (n) { return [n.x, n.y]; });
    }
    var selected = state.nodeIndex[state.selected];
    selected.x = 0;
    selected.y = 0;
    var incoming = new Set(selected.inbound);
    var outgoing = new Set(selected.outbound);
    var groups = [[], [], []];
    state.nodes.forEach(function (n) {
      if (!n._visible || n === selected) return;
      var group = incoming.has(n.id) ? (outgoing.has(n.id) ? 2 : 0) : 1;
      groups[group].push(n);
    });
    var depth = Math.max(groups[0].length, groups[1].length);
    groups.forEach(function (nodes, group) {
      // Payload order is stable by ID. Reciprocal links occupy their own row.
      nodes.forEach(function (n, i) {
        n.x = group === 2 ? (i - (nodes.length - 1) / 2) * 180 : (group === 0 ? -240 : 240);
        n.y = group === 2 ? (depth + 1) * 22 + 60 : (i - (nodes.length - 1) / 2) * 44;
      });
    });
  }

  function matchQuery(n, parts) {
    for (var i = 0; i < parts.length; i++) {
      var p = parts[i];
      var idx = p.indexOf(':');
      if (idx > 0) {
        var kind = p.slice(0, idx).toLowerCase();
        var value = p.slice(idx + 1).toLowerCase();
        if (!value) return false;
        if (kind === 'tag') { if (!containsCI(n.tags, value)) return false; continue; }
        if (kind === 'category' || kind === 'cat') { if (!containsCI(n.categories, value)) return false; continue; }
        if (kind === 'author') { if ((n.author || '').toLowerCase() !== value) return false; continue; }
        if (kind === 'id') { if ((n.id || '').toLowerCase().indexOf(value) === -1) return false; continue; }
      }
      var hay = (n.title + ' ' + n.id + ' ' + (n.tags || []).join(' ') + ' ' + (n.categories || []).join(' ') + ' ' + (n.author || '')).toLowerCase();
      if (hay.indexOf(p) === -1) return false;
    }
    return true;
  }

  function containsCI(arr, needle) {
    for (var i = 0; i < arr.length; i++) {
      if (String(arr[i]).toLowerCase() === needle) return true;
    }
    return false;
  }

  /* -- Layout: deterministic-seeded force-directed simulation. -- */
  function reseedLayout() {
    var n = state.nodes.length;
    for (var i = 0; i < n; i++) {
      var node = state.nodes[i];
      var theta = (i + 0.5) / Math.max(1, n) * 2 * Math.PI;
      var r = Math.min(state.palette.w, state.palette.h) * (0.25 + 0.15 * hash(i));
      node.x = state.palette.w / 2 + Math.cos(theta) * r;
      node.y = state.palette.h / 2 + Math.sin(theta) * r;
      node.vx = 0;
      node.vy = 0;
    }
  }

  function hash(i) {
    var x = Math.sin(i * 9999.131) * 43758.5453;
    return x - Math.floor(x);
  }

  function isUnlinked(n) {
    return !n.inbound.length && !n.outbound.length;
  }

  // Unlinked pages sit below the linked cluster. On dense maps their
  // labels appear on demand, so they can use a more compact grid.
  function placeUnlinked() {
    var W = state.palette.w, H = state.palette.h;
    var unlinked = [];
    var linkedBottom = -Infinity;
    for (var i = 0; i < state.nodes.length; i++) {
      var n = state.nodes[i];
      if (isUnlinked(n)) unlinked.push(n);
      else if (n.y > linkedBottom) linkedBottom = n.y;
    }
    if (!unlinked.length) return;
    var compact = state.nodes.length > 24 && unlinked.length > 12;
    var cellWidth = compact ? 44 : 220;
    var rowHeight = compact ? 32 : 24;
    var gridWidth = compact ? Math.max(W, 680) : W;
    var cols = Math.min(unlinked.length, Math.max(1, Math.floor((gridWidth - 2 * VIEW_PAD) / cellWidth)));
    var rows = Math.ceil(unlinked.length / cols);
    var left = W / 2 - ((cols - 1) * cellWidth) / 2;
    var top = linkedBottom === -Infinity ? H / 2 - ((rows - 1) * rowHeight) / 2 : linkedBottom + 48;
    for (var k = 0; k < unlinked.length; k++) {
      unlinked[k].x = left + (k % cols) * cellWidth;
      unlinked[k].y = top + Math.floor(k / cols) * rowHeight;
      unlinked[k].compact = compact;
    }
  }

  function startLayout() {
    if (state._layoutRaf) return;
    var ticks = 0;
    var reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)').matches;
    var nodeTotal = state.nodes.length;
    var batchSize = nodeTotal < state.largeThreshold ? 8 : 1;
    var desired = 90;
    // Each spring's pull is split across an endpoint's edges; summed
    // unscaled pulls overshoot on hub pages and the simulation diverges.
    var degree = Object.create(null);
    for (var de = 0; de < state.edges.length; de++) {
      degree[state.edges[de][0]] = (degree[state.edges[de][0]] || 0) + 1;
      degree[state.edges[de][1]] = (degree[state.edges[de][1]] || 0) + 1;
    }
    function step() {
      var W = state.palette.w, H = state.palette.h;
      for (var i = 0; i < nodeTotal; i++) {
        var n = state.nodes[i];
        var fx = 0, fy = 0;
        if (isUnlinked(n)) continue;
        for (var j = 0; j < nodeTotal; j++) {
          if (i === j) continue;
          var m = state.nodes[j];
          if (isUnlinked(m)) continue;
          var dx = n.x - m.x, dy = n.y - m.y;
          var d2 = dx * dx + dy * dy;
          if (d2 < 0.001) d2 = 0.001;
          var f = 1800 / d2;
          fx += dx * f;
          fy += dy * f;
        }
        fx += (W / 2 - n.x) * 0.012;
        fy += (H / 2 - n.y) * 0.012;
        n.vx = (n.vx + fx * 0.0008) * 0.85;
        n.vy = (n.vy + fy * 0.0008) * 0.85;
      }
      var edges = state.edges;
      for (var k = 0; k < edges.length; k++) {
        var e = edges[k];
        var a = state.nodeIndex[e[0]];
        var b = state.nodeIndex[e[1]];
        if (!a || !b) continue;
        var ddx = b.x - a.x, ddy = b.y - a.y;
        var d = Math.sqrt(ddx * ddx + ddy * ddy);
        if (d < 0.001) d = 0.001;
        var diff = (d - desired) / d;
        var force = diff * 0.06;
        var fa = force / Math.max(1, degree[a.id]);
        var fb = force / Math.max(1, degree[b.id]);
        a.vx += ddx * fa; a.vy += ddy * fa;
        b.vx -= ddx * fb; b.vy -= ddy * fb;
      }
      // No clamping to the canvas: clamped nodes stack on the border. The
      // viewBox is fitted to the visible nodes instead (see fitView).
      for (var l = 0; l < nodeTotal; l++) {
        var nd = state.nodes[l];
        if (isUnlinked(nd)) continue;
        nd.x += nd.vx;
        nd.y += nd.vy;
      }
    }
    function tick() {
      for (var batch = 0; batch < batchSize; batch++) step();
      ticks += batchSize;
      placeUnlinked();
      if (!reducedMotion || ticks === 160) updatePositions();
      if (ticks < 160) {
        state._layoutRaf = requestAnimationFrame(tick);
      } else {
        state._layoutRaf = null;
      }
    }
    state._layoutRaf = requestAnimationFrame(tick);
  }

  function stopLayout() {
    if (!state._layoutRaf) return;
    cancelAnimationFrame(state._layoutRaf);
    state._layoutRaf = null;
    updatePositions();
  }

  /* -- Rendering -- */
  function renderControls() {
    if (els.counts) {
      var c = countVisible();
      els.counts.textContent = state.suppressed ? state.nodes.length + ' pages' :
        (c === state.nodes.length ? c : c + ' of ' + state.nodes.length) + ' pages';
    }
    setAria(els.toggleRender, !!state.filter.render);
    setAria(els.toggleRaw, !!state.filter.raw);
    setAria(els.toggleStub, !!state.filter.stub);
    setAria(els.toggleOrphan, !!state.filter.orphan);
    setAria(els.toggleUnlinked, state.showUnlinked);
    els.toggleUnlinked.disabled = state.filter.focus || state.suppressed || !!state.filter.query.trim();
    if (els.toggleFocus) {
      setAria(els.toggleFocus, !!state.filter.focus);
      els.toggleFocus.disabled = !state.selected;
    }
  }

  function countVisible() {
    var n = 0;
    for (var i = 0; i < state.nodes.length; i++) if (state.nodes[i]._visible) n++;
    return n;
  }

  function setAria(el, p) { if (el) el.setAttribute('aria-pressed', p ? 'true' : 'false'); }

  function renderGraph() {
    var visible = countVisible();
    var ready = !state.suppressed && visible > 0;
    var hasQuery = !!state.filter.query.trim();
    var noMatches = hasQuery && !state.nodes.some(function (n) { return n._matches; });
    els.searchFeedback.textContent = noMatches ? 'No pages match your search.' : '';
    els.svg.toggleAttribute('hidden', !ready);
    els.controls.toggleAttribute('hidden', !ready);
    els.viewHint.toggleAttribute('hidden', !ready);
    els.status.toggleAttribute('hidden', !state.suppressed || visible === 0);
    els.status.textContent = state.suppressed && visible > 0 ? 'Search for a page to open the map.' : '';
    els.noResults.toggleAttribute('hidden', visible !== 0 || hasQuery);
    if (!ready) {
      if (els.svg.contains(document.activeElement)) els.searchInput.focus({ preventScroll: true });
      els.nodesLayer.replaceChildren();
      els.edgesLayer.replaceChildren();
      return;
    }

    var previous = document.activeElement.closest('.kgx-node');
    var active = state.nodeIndex[state.activeNode];
    if (!active || !active._visible) {
      var selected = state.nodeIndex[state.selected];
      state.activeNode = selected && selected._visible ? selected.id : state.nodes.find(function (n) { return n._visible; }).id;
    }
    drawEdges();
    drawNodes();
    fitView();
    if (previous) {
      els.nodesLayer.querySelector('[tabindex="0"]').focus({ preventScroll: true });
    }
  }

  function drawEdges() {
    if (!els.edgesLayer) return;
    while (els.edgesLayer.firstChild) els.edgesLayer.removeChild(els.edgesLayer.firstChild);
    var es = state.edges;
    for (var i = 0; i < es.length; i++) {
      var e = es[i];
      var a = state.nodeIndex[e[0]];
      var b = state.nodeIndex[e[1]];
      if (!a || !b) continue;
      if (!a._visible || !b._visible) continue;
      var connected = state.selected === a.id || state.selected === b.id;
      if (state.filter.focus && !connected) continue;
      var line = document.createElementNS(NS, state.filter.focus ? 'path' : 'line');
      if (state.filter.focus) {
        line.setAttribute('marker-end', 'url(#kgx-arrow)');
        if (a === b) {
          line.setAttribute('d', 'M -7 -7 C -32 -48 32 -48 7 -7');
        } else {
          var dx = b.x - a.x, dy = b.y - a.y;
          var distance = Math.hypot(dx, dy);
          var offset = b.outbound.indexOf(a.id) >= 0 ? 4 : 0;
          var ox = -dy / distance * offset, oy = dx / distance * offset;
          line.setAttribute('d', 'M ' + (a.x + ox + 10 * dx / distance) + ' ' + (a.y + oy + 10 * dy / distance) +
            ' L ' + (b.x + ox - 11 * dx / distance) + ' ' + (b.y + oy - 11 * dy / distance));
        }
        line.setAttribute('fill', 'none');
      } else {
        line.setAttribute('x1', a.x);
        line.setAttribute('y1', a.y);
        line.setAttribute('x2', b.x);
        line.setAttribute('y2', b.y);
      }
      line.setAttribute('class', 'kgx-edge' + (connected ? ' connected' : state.selected ? ' dim' : ''));
      line.setAttribute('data-src', a.id);
      line.setAttribute('data-tgt', b.id);
      line.setAttribute('focusable', 'false');
      line.setAttribute('aria-hidden', 'true');
      els.edgesLayer.appendChild(line);
    }
  }

  function drawNodes() {
    if (!els.nodesLayer) return;
    while (els.nodesLayer.firstChild) els.nodesLayer.removeChild(els.nodesLayer.firstChild);
    var selected = state.selected && state.nodeIndex[state.selected];
    var neighbors = new Set(selected ? selected.inbound.concat(selected.outbound) : []);
    var metrics = document.createElement('canvas').getContext('2d');
    metrics.font = 'bold 12px ' + getComputedStyle(document.body).fontFamily;
    var ns = state.nodes;
    for (var i = 0; i < ns.length; i++) {
      var n = ns[i];
      if (!n._visible) continue;
      if (!n.labelWidth) n.labelWidth = metrics.measureText(truncate(n.title, 28)).width + 4;
      var g = document.createElementNS(NS, 'g');
      var klass = 'kgx-node';
      if (n.render && !n.stub) klass += ' render';
      if (n.raw) klass += ' raw';
      if (n.stub) klass += ' stub';
      if (n.orphan) klass += ' orphan';
      if (n.compact && !state.filter.query) klass += ' compact';
      if (selected && selected.id === n.id) klass += ' selected labeled';
      else if (neighbors.has(n.id)) klass += ' labeled';
      else if (selected) klass += ' dim';
      else if (n.hub) klass += ' labeled';
      g.setAttribute('class', klass);
      g.setAttribute('data-id', n.id);
      g.setAttribute('tabindex', n.id === state.activeNode ? '0' : '-1');
      g.setAttribute('role', 'button');
      g.setAttribute('aria-pressed', String(state.selected === n.id));
      g.setAttribute('aria-label', describeNode(n));
      var c = document.createElementNS(NS, 'circle');
      c.setAttribute('r', n.stub ? 6 : (n.raw ? 7 : 9));
      c.setAttribute('cx', n.x);
      c.setAttribute('cy', n.y);
      c.setAttribute('focusable', 'false');
      c.setAttribute('aria-hidden', 'true');
      g.appendChild(c);
      var t = document.createElementNS(NS, 'text');
      t.setAttribute('x', n.x + 12);
      t.setAttribute('y', n.y + 4);
      t.setAttribute('focusable', 'false');
      t.setAttribute('aria-hidden', 'true');
      t.textContent = truncate(n.title || n.id, 28);
      g.appendChild(t);
      g.addEventListener('click', onNodeActivate);
      g.addEventListener('keydown', onNodeKey);
      g.addEventListener('focus', function () {
        var previous = els.nodesLayer.querySelector('[tabindex="0"]');
        if (previous) previous.setAttribute('tabindex', '-1');
        this.setAttribute('tabindex', '0');
        state.activeNode = this.dataset.id;
        keepNodeInView(state.nodeIndex[state.activeNode]);
      });
      els.nodesLayer.appendChild(g);
    }
  }

  function describeNode(n) {
    var label = (n.title || n.id) + ' — ';
    if (n.stub) label += 'missing-stub node';
    else if (n.raw) label += 'unrendered raw markdown';
    else if (n.orphan) label += 'orphan page';
    else label += 'rendered page';
    return label;
  }

  function truncate(s, n) {
    if (!s) return '';
    return s.length > n ? s.slice(0, n - 1) + '…' : s;
  }

  function updatePositions() {
    if (!els.nodesLayer) return;
    if (state.filter.focus) {
      fitView();
      return;
    }
    var circles = els.nodesLayer.querySelectorAll('g.kgx-node');
    for (var i = 0; i < circles.length; i++) {
      var g = circles[i];
      var id = g.getAttribute('data-id');
      var n = state.nodeIndex[id];
      if (!n) continue;
      var c = g.querySelector('circle');
      var t = g.querySelector('text');
      if (c) { c.setAttribute('cx', n.x); c.setAttribute('cy', n.y); }
      if (t) { t.setAttribute('x', n.x + 12); t.setAttribute('y', n.y + 4); }
    }
    if (!els.edgesLayer) return;
    var lines = els.edgesLayer.childNodes;
    for (var k = 0; k < lines.length; k++) {
      var line = lines[k];
      var sa = state.nodeIndex[line.getAttribute('data-src')];
      var sb = state.nodeIndex[line.getAttribute('data-tgt')];
      if (!sa || !sb || !sa._visible || !sb._visible) {
        line.setAttribute('display', 'none');
        continue;
      }
      line.removeAttribute('display');
      line.setAttribute('x1', sa.x);
      line.setAttribute('y1', sa.y);
      line.setAttribute('x2', sb.x);
      line.setAttribute('y2', sb.y);
    }
    fitView();
  }

  var MIN_LABEL_PIXELS = 10;
  var VIEW_PAD = 24;

  function fitView() {
    if (els.svg.hasAttribute('hidden')) return;
    var width = state.palette.w, height = state.palette.h;
    var minX = Infinity, minY = Infinity, maxX = -Infinity, maxY = -Infinity;
    for (var i = 0; i < state.nodes.length; i++) {
      var n = state.nodes[i];
      if (!n._visible) continue;
      minX = Math.min(minX, n.x - 10);
      maxX = Math.max(maxX, n.x + 12 + n.labelWidth);
      minY = Math.min(minY, n.y - 10);
      maxY = Math.max(maxY, n.y + 10);
    }
    if (minX === Infinity) return;
    var scale = Math.min(state.filter.focus ? 1.25 : 1,
      width / (maxX - minX + 2 * VIEW_PAD), height / (maxY - minY + 2 * VIEW_PAD));
    if (scale * 12 < MIN_LABEL_PIXELS) {
      // At low zoom labels keep a fixed screen width while node positions shrink.
      var visible = state.nodes.filter(function (n) { return n._visible; });
      visible.forEach(function (n) {
        var available = Math.max(1, width - n.labelWidth * MIN_LABEL_PIXELS / 12);
        scale = Math.min(scale, available / (n.x + 12 - minX + 2 * VIEW_PAD));
      });
      maxX = -Infinity;
      visible.forEach(function (n) {
        maxX = Math.max(maxX, n.x + 12 + n.labelWidth * MIN_LABEL_PIXELS / (12 * scale));
      });
    }
    state.fittedView = { x: (minX + maxX) / 2, y: (minY + maxY) / 2, scale: scale };
    renderView();
  }

  function renderView() {
    var view = state.camera || state.fittedView;
    var width = state.palette.w / view.scale, height = state.palette.h / view.scale;
    var left = view.x - width / 2, top = view.y - height / 2;
    var overview = countVisible() > 24 && view.scale < 1.15;
    var fontSize = Math.max(12, MIN_LABEL_PIXELS / view.scale);
    if (state.filter.focus) {
      var markerSize = Math.max(8, 6 / view.scale);
      $('kgx-arrow').setAttribute('markerWidth', markerSize);
      $('kgx-arrow').setAttribute('markerHeight', markerSize);
    }
    els.svg.setAttribute('viewBox', [left, top, width, height].join(' '));
    els.svg.classList.toggle('overview', overview);
    els.svg.style.setProperty('--kgx-label-size', fontSize + 'px');
    avoidLabelOverlaps({ left: left, top: top, right: left + width, bottom: top + height }, fontSize, overview);
    els.zoomIn.disabled = view.scale >= 4;
    els.zoomOut.disabled = view.scale <= state.fittedView.scale / 2;
  }

  function avoidLabelOverlaps(bounds, fontSize, overview) {
    var nodes = Array.from(els.nodesLayer.children);
    var selected = els.nodesLayer.querySelector('.selected');
    var labels = [];
    if (selected) placeLabel(selected);
    nodes.forEach(function (el) { if (el !== selected) placeLabel(el); });

    function placeLabel(el) {
      var n = state.nodeIndex[el.dataset.id];
      var x = n.x + 12, y = n.y + 4;
      var right = x + n.labelWidth * fontSize / 12;
      var top = y - fontSize;
      var bottom = y + fontSize * 0.4;
      var inView = right >= bounds.left && x <= bounds.right && bottom >= bounds.top && top <= bounds.bottom;
      var candidate = !el.classList.contains('compact') && (!overview || el.classList.contains('labeled'));
      var overlaps = candidate && inView && labels.some(function (r) {
        return x < r.right && right > r.left && top < r.bottom && bottom > r.top;
      });
      el.classList.toggle('label-overlap', overlaps);
      if (!overlaps && inView && (candidate || el === selected)) {
        labels.push({ left: x, right: right, top: top, bottom: bottom });
      }
    }
  }

  function manualView() {
    if (!state.camera) state.camera = Object.assign({}, state.fittedView);
    return state.camera;
  }

  function zoomBy(factor) {
    var view = manualView();
    view.scale = Math.max(state.fittedView.scale / 2, Math.min(4, view.scale * factor));
    renderView();
  }

  function keepNodeInView(n) {
    var view = state.camera || state.fittedView;
    if (!view) return;
    var halfWidth = state.palette.w / (2 * view.scale);
    var halfHeight = state.palette.h / (2 * view.scale);
    if (Math.abs(n.x - view.x) < halfWidth - 12 && Math.abs(n.y - view.y) < halfHeight - 12) return;
    view = manualView();
    view.x = n.x;
    view.y = n.y;
    renderView();
  }

  function bindCamera() {
    els.zoomIn.addEventListener('click', function () { zoomBy(1.4); });
    els.zoomOut.addEventListener('click', function () { zoomBy(1 / 1.4); });
    els.fitView.addEventListener('click', function () {
      state.camera = null;
      fitView();
    });

    var drag = null;
    els.svg.addEventListener('pointerdown', function (e) {
      if (!e.isPrimary || e.button !== 0) return;
      drag = { id: e.pointerId, x: e.clientX, y: e.clientY, view: null };
    });
    els.svg.addEventListener('pointermove', function (e) {
      if (!drag || e.pointerId !== drag.id) return;
      var dx = e.clientX - drag.x, dy = e.clientY - drag.y;
      if (!drag.view) {
        if (Math.hypot(dx, dy) < 5) return;
        drag.view = Object.assign({}, manualView());
        els.svg.setPointerCapture(e.pointerId);
        els.svg.classList.add('panning');
      }
      state.camera.x = drag.view.x - dx / drag.view.scale;
      state.camera.y = drag.view.y - dy / drag.view.scale;
      renderView();
    });
    function finishDrag(e) {
      if (!drag || e.pointerId !== drag.id) return;
      drag = null;
      els.svg.classList.remove('panning');
    }
    els.svg.addEventListener('pointerup', finishDrag);
    els.svg.addEventListener('pointercancel', finishDrag);
    els.svg.addEventListener('lostpointercapture', finishDrag);
    els.svg.addEventListener('pointerleave', function (e) {
      if (drag && !drag.view) finishDrag(e);
    });

    els.svg.addEventListener('keydown', function (e) {
      if (e.target !== els.svg || e.altKey || e.ctrlKey || e.metaKey) return;
      var directions = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
      var delta = directions[e.key];
      if (delta) {
        var view = manualView();
        view.x += delta[0] * 48 / view.scale;
        view.y += delta[1] * 48 / view.scale;
        renderView();
      } else if (e.key === '+' || e.key === '=') zoomBy(1.4);
      else if (e.key === '-') zoomBy(1 / 1.4);
      else return;
      e.preventDefault();
    });
  }

  function renderDetail(n) {
    els.mobileSelection.toggleAttribute('hidden', !n);
    els.selectedTitle.textContent = n ? n.title : '';
    els.returnMap.toggleAttribute('hidden', !n);
    els.detailsLink.toggleAttribute('hidden', !n);
    els.detailClose.toggleAttribute('hidden', !n);
    els.detailEmpty.toggleAttribute('hidden', !!n);
    els.detailBody.toggleAttribute('hidden', !n);
    els.startingPages.toggleAttribute('hidden', !!n || !state.hubs.length);
    if (!n) {
      var starts = state.hubs.slice(0, 3);
      els.startingPages.innerHTML = starts.length ? '<h4>Start exploring</h4><ul>' + starts.map(function (page) {
        return '<li><a href="?' + escape(selectionParams(page.id).toString()) + '" data-node-link="' + escape(page.id) + '">' + escape(page.title) + '</a></li>';
      }).join('') + '</ul>' : '';
      els.detailBody.replaceChildren();
      return;
    }

    var html = '<h3 id="kgx-page-title" tabindex="-1">' + escape(n.title || n.id) + '</h3>';
    if (n.title !== n.id) html += '<div class="kgx-id">' + escape(n.id) + '</div>';
    if (n.url) html += '<a class="kgx-page-link" href="' + escape(n.url) + '">Open page <span aria-hidden="true">↗</span></a>';
    html += '<section class="kgx-links">';
    html += renderLinks('Links to', n.outbound, 'No outgoing links.');
    html += renderLinks('Linked from', n.inbound, 'No incoming links.');
    html += '</section>';
    if (n.tags.length || n.categories.length) {
      html += '<div class="kgx-tags">';
      n.tags.forEach(function (t) { html += '<span class="tag">#' + escape(t) + '</span>'; });
      n.categories.forEach(function (c) { html += '<span class="tag">' + escape(c) + '</span>'; });
      html += '</div>';
    }
    html += '<dl><dt>Type</dt><dd>' + escape(describeNodeShort(n)) + '</dd>';
    if (n.author) html += '<dt>Author</dt><dd>' + escape(n.author) + '</dd>';
    if (n.date) html += '<dt>Date</dt><dd>' + escape(n.date) + '</dd>';
    if (n.word_count) html += '<dt>Words</dt><dd>' + escape(String(n.word_count)) + '</dd>';
    els.detailBody.innerHTML = html + '</dl>';
    els.detail.scrollTop = 0;
  }

  function renderLinks(title, ids, emptyMessage) {
    var html = '<h4>' + title + ' (' + ids.length + ')</h4>';
    if (!ids.length) return html + '<p>' + emptyMessage + '</p>';
    html += '<ul>';
    ids.slice().sort().forEach(function (id) {
      var n = state.nodeIndex[id];
      if (!n) return;
      var params = selectionParams(id);
      html += '<li><a href="?' + escape(params.toString()) + '" data-node-link="' + escape(id) + '">' + escape(n.title) + '</a></li>';
    });
    return html + '</ul>';
  }

  function describeNodeShort(n) {
    if (n.stub) return 'stub (missing target)';
    if (n.raw) return 'raw markdown (render: false)';
    if (n.orphan) return 'orphan rendered page';
    return 'rendered page';
  }

  function escape(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) {
      return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c];
    });
  }

  /* -- Events -- */
  function isUnmodifiedClick(e) {
    return e.button === 0 && !(e.metaKey || e.ctrlKey || e.shiftKey || e.altKey);
  }

  function bindEvents() {
    els.searchInput.addEventListener('input', onSearchInput);
    els.searchInput.addEventListener('keydown', onSearchKey);
    els.searchInput.addEventListener('focus', showSuggestions);
    els.searchInput.addEventListener('blur', hideSuggestions);
    // Keep focus on the combobox until a pointer pick is committed.
    els.suggestions.addEventListener('mousedown', function (e) { e.preventDefault(); });
    els.suggestions.addEventListener('click', function (e) {
      var option = e.target.closest('[data-suggest]');
      if (option) selectNode(option.dataset.suggest, true);
    });

    [els.toggleRender, els.toggleRaw, els.toggleStub, els.toggleOrphan].forEach(function (button) {
      button.addEventListener('click', function () {
        var key = this.dataset.filter;
        state.filter[key] = !state.filter[key];
        state.camera = null;
        refreshGraph();
      });
    });
    els.toggleUnlinked.addEventListener('click', function () {
      state.showUnlinked = !state.showUnlinked;
      state.camera = null;
      refreshGraph();
    });
    document.querySelectorAll('[data-view-details]').forEach(function (link) {
      link.addEventListener('click', function (e) {
        if (!isUnmodifiedClick(e)) return;
        e.preventDefault();
        $('kgx-page-title').focus();
      });
    });
    els.returnMap.addEventListener('click', function () {
      var node = els.nodesLayer.querySelector('[tabindex="0"]');
      (node || els.searchInput).focus();
    });
    els.toggleFocus.addEventListener('click', function () {
      if (!state.selected) return;
      state.filter.focus = !state.filter.focus;
      if (state.filter.focus) clearSearch();
      state.camera = null;
      refreshGraph();
      renderDetail(state.nodeIndex[state.selected]);
      updateUrl(true);
    });
    els.detailClose.addEventListener('click', function () {
      selectNode(null, false);
      els.searchInput.focus();
    });
    els.detail.addEventListener('click', function (e) {
      var link = e.target.closest('[data-node-link]');
      if (!link || !isUnmodifiedClick(e)) return;
      e.preventDefault();
      selectNode(link.dataset.nodeLink, true);
    });

    if (window.ResizeObserver) new ResizeObserver(onResize).observe(els.canvasWrap);
    else window.addEventListener('resize', onResize);
    window.addEventListener('popstate', function () {
      var id = readQueryParam('node');
      var selected = id && state.nodeIndex[id] ? id : null;
      var focus = focusFromURL(selected);
      if (selected === state.selected && focus === state.filter.focus) return;
      state.selected = selected;
      state.filter.focus = focus;
      state.camera = null;
      clearSearch();
      state.activeNode = selected;
      state.suppressed = !selected && state.nodes.length >= state.largeThreshold;
      refreshSelection();
    });
  }

  function onSearchInput() {
    if (!state.camera && !state.filter.focus && !state.suppressed && state.fittedView) manualView();
    state.filter.query = els.searchInput.value;
    if (state.filter.query.trim() && state.filter.focus && state.nodes.length < state.largeThreshold) {
      state.filter.focus = false;
      updateUrl(false);
      renderDetail(state.nodeIndex[state.selected]);
    }
    if (!state.filter.query) state.camera = null;
    refreshGraph();
    showSuggestions();
  }

  function onSearchKey(e) {
    if (e.isComposing || e.ctrlKey || e.metaKey || e.altKey || e.shiftKey) return;
    if (e.key === 'Escape') {
      clearSearch();
      refreshGraph();
      e.preventDefault();
      return;
    }
    if (els.suggestions.hidden) {
      if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp') return;
      showSuggestions();
      if (els.suggestions.hidden) return;
    }
    var options = els.suggestions.children;
    if (e.key === 'Enter') {
      selectNode(options[Math.max(0, state.activeSuggestion)].dataset.suggest, true);
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      var index = state.activeSuggestion;
      if (index >= 0) options[index].setAttribute('aria-selected', 'false');
      if (e.key === 'ArrowDown') index = (index + 1) % options.length;
      else index = index <= 0 ? options.length - 1 : index - 1;
      state.activeSuggestion = index;
      options[index].setAttribute('aria-selected', 'true');
      els.searchInput.setAttribute('aria-activedescendant', options[index].id);
      options[index].scrollIntoView({ block: 'nearest' });
    } else { return; }
    e.preventDefault();
  }

  function showSuggestions() {
    hideSuggestions();
    if (!state.filter.query.trim()) return;
    var query = state.filter.query.trim().toLowerCase().replace(/^id:(\S+)$/, '$1');
    function rank(n) {
      var title = n.title.toLowerCase(), id = n.id.toLowerCase();
      if (title === query || id === query) return 0;
      if (title.startsWith(query) || id.startsWith(query)) return 1;
      return 2;
    }
    var matches = state.nodes.filter(function (n) { return n._matches; })
      .sort(function (a, b) { return rank(a) - rank(b); }).slice(0, 20);
    if (!matches.length) return;
    els.suggestions.innerHTML = matches.map(function (n, i) {
      return '<div class="kgx-suggestion" role="option" aria-selected="false" id="kgx-match-' + i +
        '" data-suggest="' + escape(n.id) + '">' + escape(n.title) + '<div class="meta">' + escape(n.id) + '</div></div>';
    }).join('');
    show(els.suggestions);
    els.searchInput.setAttribute('aria-expanded', 'true');
  }

  function hideSuggestions() {
    hide(els.suggestions);
    state.activeSuggestion = -1;
    if (els.suggestions.children.length) els.suggestions.replaceChildren();
    els.searchInput.setAttribute('aria-expanded', 'false');
    els.searchInput.removeAttribute('aria-activedescendant');
  }

  function clearSearch() {
    state.filter.query = '';
    els.searchInput.value = '';
    hideSuggestions();
  }

  function onNodeActivate(e) {
    selectNode(e.currentTarget.dataset.id, false);
  }

  function onNodeKey(e) {
    if (e.key === 'Enter' || e.key === ' ') {
      e.preventDefault();
      selectNode(e.currentTarget.dataset.id, false);
      return;
    }
    var directions = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] };
    var dir = directions[e.key];
    if (!dir || e.ctrlKey || e.metaKey || e.altKey) return;
    e.preventDefault();
    var origin = state.nodeIndex[e.currentTarget.dataset.id];
    var best = null, score = Infinity;
    Array.from(els.nodesLayer.children).forEach(function (el) {
      var n = state.nodeIndex[el.dataset.id];
      var dx = n.x - origin.x, dy = n.y - origin.y;
      var forward = dx * dir[0] + dy * dir[1];
      if (forward <= 0) return;
      var cost = (dx * dx + dy * dy) / forward;
      if (cost < score) { best = el; score = cost; }
    });
    if (best) best.focus({ preventScroll: true });
  }

  function selectNode(id, openDetails) {
    var refit = state.suppressed || state.filter.focus || !!state.filter.query || !id;
    if (id && state.suppressed) state.filter.focus = true;
    state.selected = id;
    state.activeNode = id;
    if (!id) state.filter.focus = false;
    clearSearch();
    state.suppressed = !id && state.nodes.length >= state.largeThreshold;
    if (refit) state.camera = null;
    refreshSelection();
    if (id && !refit) keepNodeInView(state.nodeIndex[id]);
    if (openDetails) $('kgx-page-title').focus();
    updateUrl(true);
  }

  function refreshSelection() {
    refreshGraph();
    renderDetail(state.selected && state.nodeIndex[state.selected]);
  }

  function refreshGraph() {
    if (!state.data) return;
    applyFilter();
    arrangeView();
    renderControls();
    renderGraph();
  }

  function readQueryParam(name) {
    return new URLSearchParams(window.location.search).get(name);
  }

  function selectionParams(id) {
    var params = new URLSearchParams(window.location.search);
    if (id) params.set('node', id); else params.delete('node');
    if (id && (state.filter.focus || state.suppressed)) params.set('focus', 'true');
    else if (id && state.nodes.length >= state.largeThreshold) params.set('focus', 'false');
    else params.delete('focus');
    return params;
  }

  function updateUrl(push) {
    var next = selectionParams(state.selected).toString();
    var query = next ? '?' + next : '';
    if (query === window.location.search) return;
    var url = window.location.pathname + query + window.location.hash;
    if (push) window.history.pushState({}, '', url);
    else window.history.replaceState({}, '', url);
  }

  function measureCanvas() {
    if (!els.canvasWrap) return;
    state.palette.w = Math.max(1, els.canvasWrap.clientWidth);
    state.palette.h = Math.max(1, els.canvasWrap.clientHeight);
  }

  function onResize() {
    measureCanvas();
    updatePositions();
  }

  function renderError(err) {
    hide(els.loading);
    show(els.error);
    els.error.textContent = 'Error loading graph: ' + (err && err.message ? err.message : String(err));
  }

  function show(el) { if (el) el.removeAttribute('hidden'); }
  function hide(el) { if (el) el.setAttribute('hidden', ''); }

  if (document.readyState === 'loading') {
    document.addEventListener('DOMContentLoaded', init);
  } else { init(); }
})();
