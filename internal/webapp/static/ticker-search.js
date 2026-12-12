// Only one category search can be active at a time.
function initTickerSearch(onPick) {
  let input, list, timer, controller;
  let selected = -1;
  let pending = false, acceptExact = false;

  function close() {
    clearTimeout(timer);
    controller?.abort();
    if (!input) return;
    input.setAttribute('aria-expanded', 'false');
    input.removeAttribute('aria-activedescendant');
    list.replaceChildren();
    list.hidden = true;
    input = list = null;
    selected = -1;
    pending = acceptExact = false;
  }

  function position() {
    const box = input.getBoundingClientRect();
    const top = document.querySelector('.sticky-top-bar').getBoundingClientRect().bottom;
    const viewport = window.visualViewport;
    const below = (viewport ? viewport.height + viewport.offsetTop : innerHeight) - box.bottom - 12;
    const above = box.top - Math.max(top, viewport?.offsetTop || 0) - 12;
    const up = below < 245 && above > below;
    list.classList.toggle('above', up);
    list.style.maxHeight = Math.min(300, Math.max(90, up ? above : below)) + 'px';
  }

  function activate(index) {
    const options = list.querySelectorAll('[role=option]');
    if (!options.length) return;
    selected = (index + options.length) % options.length;
    options.forEach((el, i) => el.setAttribute('aria-selected', String(selected === i)));
    input.setAttribute('aria-activedescendant', options[selected].id);
    const option = options[selected];
    if (option.offsetTop < list.scrollTop) list.scrollTop = option.offsetTop;
    else if (option.offsetTop + option.offsetHeight > list.scrollTop + list.clientHeight) {
      list.scrollTop = option.offsetTop + option.offsetHeight - list.clientHeight;
    }
  }

  function pick(item) {
    const field = input;
    close();
    field.value = '';
    onPick(item.dataset.symbol, item.dataset.name, field);
  }

  function status(message) {
    list.innerHTML = `<div class="ticker-message" role="status">${esc(message)}</div>`;
  }

  async function search(query, signal) {
    try {
      const response = await fetch('/api/search?q=' + encodeURIComponent(query), { signal });
      if (!response.ok) throw new Error('Search failed');
      const data = await response.json();
      if (signal.aborted) return;
      pending = false;
      const matches = new Map();
      for (const q of data.quotes || []) {
        const symbol = q.symbol?.trim().toUpperCase();
        if (!symbol || ['OPTION', 'FUTURE'].includes(q.quoteType) || matches.has(symbol)) continue;
        matches.set(symbol, q);
      }
      if (!matches.size) {
        status('No matches. Try a different ticker or company.');
        return;
      }

      const symbols = [];
      list.innerHTML = Array.from(matches, ([symbol, q], i) => {
        const existing = portfolio.stocks.find(s => s.ticker.toUpperCase() === symbol);
        const name = q.longname || q.shortname || symbol;
        if (!existing) symbols.push(symbol);
        const detail = existing
          ? `<span class="ticker-existing">View · ${esc(existing.category || 'Unassigned')}</span>`
          : `<span class="ticker-market">${esc(q.exchDisp || q.exchange || q.quoteType || '')}</span>
             <span class="sugg-change" data-price></span>`;
        return `<div role="option" aria-selected="false" id="${list.id}-${i}"
            data-symbol="${esc(symbol)}" data-name="${esc(name)}" class="ticker-result">
          <strong>${esc(symbol)}</strong><span class="sugg-name">${esc(name)}</span>${detail}
        </div>`;
      }).join('');
      list.scrollTop = 0;
      position();
      const exact = Array.from(matches.keys()).indexOf(query.toUpperCase());
      // A quick Enter before results arrive is only safe on an exact ticker.
      if (acceptExact && exact >= 0) {
        pick(list.children[exact]);
        return;
      }
      activate(Math.max(0, exact));
      if (!symbols.length) return;
      try {
        const prices = await fetch('/api/quotes?tickers=' + encodeURIComponent(symbols.join(',')), { signal });
        if (!prices.ok) return;
        const changes = await prices.json();
        if (signal.aborted) return;
        for (const el of list.querySelectorAll('[data-price]')) {
          const change = changes[el.parentElement.dataset.symbol]?.change;
          if (!Number.isFinite(change)) continue;
          el.textContent = (change >= 0 ? '+' : '') + change.toFixed(2) + '%';
          el.classList.add(change >= 0 ? 'up' : 'down');
        }
      } catch { /* A missing quote must not prevent adding a ticker. */ }
    } catch {
      if (signal.aborted) return;
      pending = false;
      status('Search unavailable. Press Enter to retry.');
    }
  }

  function start(field) {
    close();
    const query = field.value.trim();
    if (!query) return;
    input = field;
    list = field.parentElement.querySelector('.ticker-results');
    input.setAttribute('aria-expanded', 'true');
    list.hidden = false;
    pending = true;
    status('Searching…');
    position();
    controller = new AbortController();
    timer = setTimeout(() => search(query, controller.signal), 220);
  }

  document.addEventListener('input', e => {
    if (e.target.matches('[data-ticker-search]')) start(e.target);
  });
  document.addEventListener('focusin', e => {
    if (e.target.matches('[data-ticker-search]') && e.target.value) start(e.target);
  });
  document.addEventListener('focusout', e => {
    if (input === e.target) close();
  });
  // Keep focus in the combobox until the click, including on touch screens.
  document.addEventListener('mousedown', e => {
    if (list?.contains(e.target)) e.preventDefault();
  });
  document.addEventListener('click', e => {
    if (!input) return;
    const item = e.target.closest('[role=option]');
    if (item && list.contains(item)) pick(item);
  });
  document.addEventListener('keydown', e => {
    if (e.isComposing || !e.target.matches('[data-ticker-search]')) return;
    if (e.key === 'Escape') {
      e.target.value = '';
      close();
    } else if (e.key === 'Enter') {
      e.preventDefault();
      if (selected >= 0) pick(list.querySelector('[aria-selected=true]'));
      else if (pending) acceptExact = true;
      else if (e.target.value) start(e.target);
    } else if (input && (e.key === 'ArrowDown' || e.key === 'ArrowUp')) {
      e.preventDefault();
      activate(selected + (e.key === 'ArrowDown' ? 1 : -1));
    }
  });
  window.visualViewport?.addEventListener('resize', () => { if (input) position(); });
  return close;
}

// A move can create the Unassigned group. A search needs an existing input.
function chooseTickerCategory(title, current, onChoose) {
  const dialog = document.getElementById('ticker-destination');
  const filter = dialog.querySelector('input');
  const choices = dialog.querySelector('.destination-options');
  dialog.querySelector('h2').textContent = title;
  filter.value = '';
  const categories = [...portfolio.categories].sort((a, b) => a.order - b.order);
  if (current !== undefined || categoryInput('')) categories.push({ name: '', emoji: '' });

  function showChoices() {
    const query = filter.value.trim().toLowerCase();
    choices.replaceChildren();
    for (const cat of categories) {
      const name = cat.name || 'Unassigned';
      if (!name.toLowerCase().includes(query)) continue;
      const btn = document.createElement('button');
      btn.textContent = [toEmoji(cat.emoji), name].filter(Boolean).join(' ');
      btn.disabled = current === cat.name;
      btn.onclick = () => { dialog.close(); onChoose(cat.name); };
      choices.appendChild(btn);
    }
    if (!choices.children.length) choices.textContent = 'No matching categories';
    choices.scrollTop = 0;
  }

  filter.oninput = showChoices;
  dialog.onkeydown = e => {
    if (e.isComposing) return;
    const buttons = Array.from(choices.querySelectorAll('button:enabled'));
    if (e.key === 'Enter' && e.target === filter) {
      e.preventDefault();
      if (filter.value.trim() && buttons.length === 1) buttons[0].click();
      else buttons[0]?.focus();
    } else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault();
      const index = buttons.indexOf(e.target) + (e.key === 'ArrowDown' ? 1 : -1);
      (buttons[index] || filter).focus();
    }
  };
  showChoices();
  dialog.showModal();
  filter.focus();
}
