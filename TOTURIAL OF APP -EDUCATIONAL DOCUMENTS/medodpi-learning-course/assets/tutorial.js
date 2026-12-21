(() => {
  let savedTheme = '';
  try { savedTheme = localStorage.getItem('medodpi-course-theme') || ''; } catch { /* local files may block storage */ }
  const themeButtons = [...document.querySelectorAll('[data-theme-toggle]')];
  function applyTheme(theme) {
    const isDark = theme === 'dark';
    document.documentElement.dataset.theme = isDark ? 'dark' : 'light';
    themeButtons.forEach(button => {
      button.textContent = isDark ? 'Light mode' : 'Dark mode';
      button.setAttribute('aria-label', `Switch to ${isDark ? 'light' : 'dark'} theme`);
      button.setAttribute('aria-pressed', String(isDark));
    });
  }
  applyTheme(savedTheme === 'dark' ? 'dark' : 'light');
  themeButtons.forEach(button => {
    button.addEventListener('click', () => {
      const next = document.documentElement.dataset.theme === 'dark' ? 'light' : 'dark';
      applyTheme(next);
      try { localStorage.setItem('medodpi-course-theme', next); } catch { /* theme still changes for this page */ }
    });
  });

  document.querySelectorAll('.code-lesson').forEach(lesson => {
    const code = lesson.querySelector('.click-code code');
    const panel = lesson.querySelector('.line-explanation');
    const notesElement = lesson.querySelector('script[type="application/json"][data-line-notes]');
    if (!code || !panel || !notesElement) return;
    let notes = {};
    try { notes = JSON.parse(notesElement.textContent); } catch { notes = {}; }
    if (lesson.dataset.source?.startsWith('frontend/src/services/api.ts')) {
      notes['8'] = 'Closes the parenthesized return expression.';
      notes['9'] = 'Closes the url function.';
    }
    const original = code.textContent.replace(/\n$/, '');
    const lines = original.split('\n');
    const block = lesson.querySelector('.click-code');
    code.textContent = '';
    lines.forEach((text, index) => {
      const lineNumber = index + 1;
      const button = document.createElement('button');
      button.type = 'button';
      button.className = 'code-line';
      button.setAttribute('aria-label', `Explain line ${lineNumber}`);
      const number = document.createElement('span');
      number.className = 'line-no';
      number.textContent = String(lineNumber);
      const source = document.createElement('span');
      source.className = 'line-text';
      source.textContent = text || ' ';
      button.append(number, source);
      button.addEventListener('click', () => {
        lesson.querySelectorAll('.code-line.is-active').forEach(active => active.classList.remove('is-active'));
        button.classList.add('is-active');
        const explanation = notes[String(lineNumber)] || notes.default || 'Read this line together with the surrounding block. Its role is described in the file overview above.';
        panel.replaceChildren();
        const heading = document.createElement('h4');
        heading.textContent = `Line ${lineNumber}`;
        const body = document.createElement('p');
        body.textContent = explanation;
        const ref = document.createElement('div');
        ref.className = 'source-ref';
        ref.textContent = lesson.dataset.source || '';
        panel.append(heading, body, ref);
        if (block) button.scrollIntoView({ block: 'nearest' });
      });
      code.append(button);
    });
    if (lines.length) code.querySelector('.code-line')?.click();
    lesson.querySelector('[data-copy-source]')?.addEventListener('click', async event => {
      const button = event.currentTarget;
      try {
        await navigator.clipboard.writeText(original);
        button.textContent = 'Copied';
        setTimeout(() => { button.textContent = 'Copy source'; }, 1400);
      } catch {
        panel.querySelector('p')?.insertAdjacentText('beforeend', ' Select the code and copy it manually if clipboard access is unavailable.');
      }
    });
  });

  const search = document.querySelector('[data-map-search]');
  if (search) search.addEventListener('input', () => {
    const query = search.value.trim().toLowerCase();
    document.querySelectorAll('[data-map-item]').forEach(item => {
      item.classList.toggle('filtered-out', query !== '' && !item.textContent.toLowerCase().includes(query));
    });
  });
})();
