(() => {
  'use strict';

  // --- 1. Color Scheme Toggle (modern-web-guidance) ---
  const metaScheme = document.querySelector('meta[name="color-scheme"]');
  const themeToggle = document.getElementById('theme-toggle');

  function systemScheme() {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function renderedScheme() {
    try {
      const stored = localStorage.getItem('color-scheme');
      if (stored === 'light' || stored === 'dark') return stored;
    } catch (_) {}
    return systemScheme();
  }

  themeToggle?.addEventListener('click', () => {
    const target = renderedScheme() === 'dark' ? 'light' : 'dark';
    const matchesSystem = target === systemScheme();
    try {
      if (matchesSystem) localStorage.removeItem('color-scheme');
      else localStorage.setItem('color-scheme', target);
    } catch (_) {}
    metaScheme.content = matchesSystem ? 'light dark' : target;
  });

  window.addEventListener('storage', (e) => {
    if (e.key === 'color-scheme') {
      metaScheme.content = e.newValue ?? 'light dark';
    }
  });

  // --- 2. Command Category Filter ---
  const filterBtns = document.querySelectorAll('.filter-btn');
  const cmdRows = document.querySelectorAll('#commands-tbody tr');

  filterBtns.forEach((btn) => {
    btn.addEventListener('click', () => {
      const selected = btn.dataset.filter;
      filterBtns.forEach((b) => {
        b.classList.remove('active');
        b.setAttribute('aria-selected', 'false');
      });
      btn.classList.add('active');
      btn.setAttribute('aria-selected', 'true');

      cmdRows.forEach((row) => {
        const show = selected === 'all' || row.dataset.category === selected;
        row.classList.toggle('hidden-row', !show);
      });
    });
  });

  // --- 4. Copy Buttons ---
  function bindCopy(selector) {
    document.querySelectorAll(selector).forEach((btn) => {
      btn.addEventListener('click', async () => {
        const value = btn.dataset.copy ?? btn.textContent;
        const original = btn.textContent;
        try {
          await navigator.clipboard.writeText(value);
          btn.textContent = 'Copied';
          setTimeout(() => { btn.textContent = original; }, 1300);
        } catch (_) {}
      });
    });
  }
  bindCopy('.copy-cmd');
  bindCopy('.copy-inline');

  // --- 5. Gentle Scroll Reveal (IntersectionObserver) ---
  if ('IntersectionObserver' in window) {
    const revealObserver = new IntersectionObserver(
      (entries, obs) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            entry.target.classList.add('is-visible');
            obs.unobserve(entry.target);
          }
        }
      },
      { threshold: 0.08 }
    );
    document.querySelectorAll('.reveal').forEach((el) => revealObserver.observe(el));
  } else {
    document.querySelectorAll('.reveal').forEach((el) => el.classList.add('is-visible'));
  }

  // --- 6. Native Search Dialog (⌘K / /) ---
  const searchDialog = document.getElementById('search-dialog');
  const openSearchBtn = document.getElementById('open-search-btn');
  const searchInput = document.getElementById('search-input');
  const searchResults = document.getElementById('search-results');

  const searchIndex = [
    { title: 'How to talk to Lucia', desc: 'Slash commands, replying to messages, and @Lucia mentions', href: '#how-it-works' },
    { title: 'Command reference', desc: 'Complete filterable list of all WhatsApp commands', href: '#commands' },
    { title: '/download & /audio', desc: 'Download videos (MP4) or extract MP3 audio from social links', href: '#guide-media' },
    { title: '/remind, /alarm & /stop', desc: 'Natural language reminders, repeating alarms, and group-wide tags', href: '#guide-reminders' },
    { title: '/summary & /everyone', desc: 'Catch up on missed messages and tag all group members', href: '#guide-summary' },
    { title: '/list', desc: 'Shared group lists for shopping, movies, and todos', href: '#guide-lists' },
    { title: '/split, /balances & /birthdays', desc: 'Split shared bills with simplified balances and 9 AM birthday shoutouts', href: '#guide-bills' },
    { title: 'Self-hosting on a VPS', desc: 'Docker Compose setup, QR pairing, environment variables, and switching AI providers', href: '#self-hosting' },
    { title: 'System architecture', desc: 'Two-path router, media downloader, tool-calling agent, SQLite, and scheduler diagram', href: '#architecture' },
    { title: 'Frequently asked questions', desc: 'Privacy, file size limits, alarms vs reminders, and in-chat help', href: '#faq' }
  ];

  function renderSearch(query) {
    const q = query.trim().toLowerCase();
    const matches = q
      ? searchIndex.filter((item) => item.title.toLowerCase().includes(q) || item.desc.toLowerCase().includes(q))
      : searchIndex;

    searchResults.replaceChildren();
    if (matches.length === 0) {
      const li = document.createElement('li');
      li.style.padding = '12px';
      li.style.color = 'var(--text-muted)';
      li.style.fontSize = '13.5px';
      li.textContent = 'No matching topics.';
      searchResults.appendChild(li);
      return;
    }

    for (const item of matches) {
      const li = document.createElement('li');
      const a = document.createElement('a');
      a.href = item.href;

      const title = document.createElement('span');
      title.className = 'search-item-title';
      title.textContent = item.title;

      const desc = document.createElement('span');
      desc.className = 'search-item-desc';
      desc.textContent = item.desc;

      a.append(title, desc);
      a.addEventListener('click', () => searchDialog.close());
      li.appendChild(a);
      searchResults.appendChild(li);
    }
  }

  function openSearch() {
    if (!searchDialog.open) {
      searchDialog.showModal();
      searchInput.value = '';
      renderSearch('');
      searchInput.focus();
    }
  }

  openSearchBtn?.addEventListener('click', openSearch);
  searchInput?.addEventListener('input', () => renderSearch(searchInput.value));

  document.addEventListener('keydown', (e) => {
    if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === 'k') {
      e.preventDefault();
      openSearch();
    } else if (e.key === '/' && !searchDialog.open && !['INPUT', 'TEXTAREA'].includes(document.activeElement?.tagName)) {
      e.preventDefault();
      openSearch();
    }
  });

  if (!('closedBy' in HTMLDialogElement.prototype)) {
    const outside = (e, dialog) => {
      const r = dialog.getBoundingClientRect();
      return e.clientX < r.left || e.clientX > r.right || e.clientY < r.top || e.clientY > r.bottom;
    };
    let pressedOutside = false;
    searchDialog.addEventListener('pointerdown', (e) => { pressedOutside = outside(e, searchDialog); });
    searchDialog.addEventListener('pointerup', (e) => {
      if (pressedOutside && outside(e, searchDialog)) searchDialog.close();
    });
  }
})();
