(() => {
  'use strict';

  // --- 1. Color Scheme Toggle (follows modern-web-guidance dark-mode-toggle) ---
  const metaScheme = document.querySelector('meta[name="color-scheme"]');
  const themeToggle = document.getElementById('theme-toggle');

  function currentSystemScheme() {
    return window.matchMedia('(prefers-color-scheme: dark)').matches ? 'dark' : 'light';
  }

  function currentRenderedScheme() {
    const stored = (() => {
      try { return localStorage.getItem('color-scheme'); } catch { return null; }
    })();
    return stored === 'light' || stored === 'dark' ? stored : currentSystemScheme();
  }

  function applyScheme(value) {
    metaScheme.content = value ?? 'light dark';
  }

  themeToggle?.addEventListener('click', () => {
    const target = currentRenderedScheme() === 'dark' ? 'light' : 'dark';
    const matchesSystem = target === currentSystemScheme();
    try {
      if (matchesSystem) {
        localStorage.removeItem('color-scheme');
      } else {
        localStorage.setItem('color-scheme', target);
      }
    } catch (_) {}
    applyScheme(matchesSystem ? 'light dark' : target);
  });

  window.addEventListener('storage', (e) => {
    if (e.key === 'color-scheme') {
      applyScheme(e.newValue);
    }
  });

  // --- 2. Interactive WhatsApp Chat Demos ---
  const demos = {
    download: [
      { role: 'user', sender: 'Alice', text: '/download https://x.com/space/status/1892301', reaction: '✅' },
      { role: 'bot', sender: 'Lucia', text: '🎬 [Video attached — 6.4 MB MP4]\nReady to play inline!' },
      { role: 'user', sender: 'Bob', text: '/audio https://youtu.be/jfKfPfyJRdk', reaction: '✅' },
      { role: 'bot', sender: 'Lucia', text: '🎵 [lofi_beats.mp3 — 4.1 MB]\nExtracted with yt-dlp + ffmpeg.' }
    ],
    reminders: [
      { role: 'user', sender: 'Charlie', text: 'Lucia, remind everyone tomorrow at 9am to bring passports' },
      { role: 'bot', sender: 'Lucia', text: 'Reminder #4 scheduled for Fri 25 Dec 2026 09:00 UTC (tagging everyone): Bring passports.' },
      { role: 'user', sender: 'Alice', text: '/alarm check the oven in 15 mins' },
      { role: 'bot', sender: 'Lucia', text: 'Alarm #5 set for 23:45 — I will keep pinging every 2 mins until you send /stop.' }
    ],
    split: [
      { role: 'user', sender: 'Alice', text: '/split I paid $60 for pizza split between Alice, Bob, Charlie' },
      { role: 'bot', sender: 'Lucia', text: 'Recorded expense #1: Alice paid USD 60.00 for pizza (split 3 ways).' },
      { role: 'user', sender: 'Bob', text: '/balances' },
      { role: 'bot', sender: 'Lucia', text: 'Current balances:\n- Bob owes Alice USD 20.00\n- Charlie owes Alice USD 20.00' }
    ],
    summary: [
      { role: 'user', sender: 'Charlie', text: '/summary' },
      { role: 'bot', sender: 'Lucia', text: 'Here is what you missed:\n• Dinner is confirmed for Saturday at 7:30 PM at Luigi’s.\n• Alice booked the table for 6 people.\n• Bob is bringing board games afterwards.' }
    ]
  };

  const waMessages = document.getElementById('wa-messages');
  const demoTabs = document.querySelectorAll('.demo-tab');

  function renderDemo(key) {
    const items = demos[key] ?? demos.download;
    waMessages.replaceChildren();
    for (const msg of items) {
      const bubble = document.createElement('div');
      bubble.className = `wa-bubble ${msg.role}`;

      const sender = document.createElement('span');
      sender.className = 'wa-sender';
      sender.textContent = msg.sender;
      bubble.appendChild(sender);

      bubble.appendChild(document.createTextNode(msg.text));

      if (msg.reaction) {
        const br = document.createElement('br');
        const badge = document.createElement('span');
        badge.className = 'wa-reaction';
        badge.textContent = msg.reaction;
        bubble.append(br, badge);
      }
      waMessages.appendChild(bubble);
    }
  }

  demoTabs.forEach((tab) => {
    tab.addEventListener('click', () => {
      demoTabs.forEach((t) => {
        t.classList.remove('active');
        t.setAttribute('aria-selected', 'false');
      });
      tab.classList.add('active');
      tab.setAttribute('aria-selected', 'true');
      renderDemo(tab.dataset.demo);
    });
  });
  renderDemo('download');

  // --- 3. Copy-to-Clipboard for Code Blocks & Command Chips ---
  function flashCopied(btn, originalLabel) {
    btn.textContent = 'Copied!';
    setTimeout(() => { btn.textContent = originalLabel; }, 1400);
  }

  document.querySelectorAll('.copy-btn').forEach((btn) => {
    btn.addEventListener('click', async () => {
      const code = btn.parentElement?.querySelector('code')?.textContent ?? '';
      try {
        await navigator.clipboard.writeText(code.trim());
        flashCopied(btn, 'Copy');
      } catch (_) {}
    });
  });

  document.querySelectorAll('.cmd-chip').forEach((chip) => {
    chip.addEventListener('click', async () => {
      const text = chip.dataset.copy ?? chip.textContent;
      const original = chip.textContent;
      try {
        await navigator.clipboard.writeText(text);
        flashCopied(chip, original);
      } catch (_) {}
    });
  });

  // --- 4. Mobile Sidebar Drawer ---
  const menuBtn = document.getElementById('mobile-menu-btn');
  const sidebar = document.getElementById('sidebar');

  menuBtn?.addEventListener('click', () => {
    const isOpen = sidebar.classList.toggle('open');
    menuBtn.setAttribute('aria-expanded', String(isOpen));
  });

  sidebar?.querySelectorAll('a').forEach((link) => {
    link.addEventListener('click', () => {
      sidebar.classList.remove('open');
      menuBtn?.setAttribute('aria-expanded', 'false');
    });
  });

  // --- 5. Sidebar Scroll Spy ---
  const navLinks = Array.from(document.querySelectorAll('.nav-link'));
  const sections = navLinks
    .map((link) => document.querySelector(link.getAttribute('href')))
    .filter(Boolean);

  if ('IntersectionObserver' in window) {
    const observer = new IntersectionObserver(
      (entries) => {
        for (const entry of entries) {
          if (entry.isIntersecting) {
            navLinks.forEach((l) => l.classList.toggle('active', l.getAttribute('href') === `#${entry.target.id}`));
          }
        }
      },
      { rootMargin: '-20% 0px -70% 0px' }
    );
    sections.forEach((sec) => observer.observe(sec));
  }

  // --- 6. Native Search Dialog (⌘K / /) ---
  const searchDialog = document.getElementById('search-dialog');
  const openSearchBtn = document.getElementById('open-search-btn');
  const searchInput = document.getElementById('search-input');
  const searchResults = document.getElementById('search-results');

  const searchIndex = [
    { title: 'Overview', desc: 'Introduction to Lucia and core capabilities', href: '#overview' },
    { title: 'Interactive Examples', desc: 'WhatsApp chat previews for downloads, alarms, bills, summaries', href: '#live-examples' },
    { title: '/download & /audio', desc: 'Download videos (MP4) or extract MP3 audio from YouTube, TikTok, X, FB, IG', href: '#media' },
    { title: '/remind, /alarm & /stop', desc: 'Natural language reminders, repeating alarms, recurring schedules, group tags', href: '#reminders' },
    { title: '/summary & /everyone', desc: 'Catch up on missed group messages and tag all members', href: '#summary' },
    { title: '/list, /split & /balances', desc: 'Shared group lists (todo, shopping, movies) and exact-cent expense splitting', href: '#lists-bills' },
    { title: '/birthdays', desc: 'Track group birthdays for automatic 9 AM shoutouts', href: '#birthdays' },
    { title: 'Command Reference', desc: 'Complete table of all slash commands and examples', href: '#commands' },
    { title: 'VPS & Docker Setup', desc: 'Deploy Lucia with Docker Compose, QR pairing, and yt-dlp cookies', href: '#deploy' },
    { title: 'Environment Variables', desc: 'ANTHROPIC_API_KEY, AI_MODEL, TIMEZONE, ALLOWED_GROUPS, size limits', href: '#configuration' },
    { title: 'Architecture & AI Providers', desc: 'Two-path router and how to add OpenAI, Gemini, or Ollama', href: '#architecture' }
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
      li.textContent = 'No matching topics found.';
      searchResults.appendChild(li);
      return;
    }

    for (const item of matches) {
      const li = document.createElement('li');
      const a = document.createElement('a');
      a.href = item.href;

      const title = document.createElement('span');
      title.className = 'search-result-title';
      title.textContent = item.title;

      const desc = document.createElement('span');
      desc.className = 'search-result-desc';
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

  // Fallback for browsers without native <dialog closedby="any">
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
