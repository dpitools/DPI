(() => {
  const dataNode = document.getElementById('source-catalog');
  const listNode = document.getElementById('source-list');
  const searchNode = document.getElementById('source-search');
  const folderNode = document.getElementById('source-folder');
  const languageNode = document.getElementById('source-language');
  const countNode = document.getElementById('source-count');
  const detailsNode = document.getElementById('file-details');
  const codeNode = document.getElementById('file-code');
  const noteNode = document.getElementById('line-note');
  const currentPathNode = document.getElementById('source-current-path');
  const codeSearch = document.getElementById('code-search');
  const codeSearchStatus = document.getElementById('code-search-status');
  const copyButton = document.getElementById('copy-source');
  if (!dataNode || !listNode || !detailsNode || !codeNode || !noteNode) return;

  let catalog;
  try { catalog = JSON.parse(dataNode.textContent); }
  catch { detailsNode.textContent = 'The source catalogue could not be read.'; return; }
  const files = catalog.files || [];
  const byPath = new Map(files.map(file => [file.path, file]));
  let activePath = '';
  let searchMatches = [];
  let searchPosition = -1;

  function make(tag, className, value) {
    const node = document.createElement(tag);
    if (className) node.className = className;
    if (value !== undefined) node.textContent = value;
    return node;
  }

  function fileFolder(file) {
    const parts = file.path.split('/');
    return parts.length > 1 ? parts.slice(0, 2).join('/') : 'Project root';
  }

  function populateSelect(select, values, placeholder) {
    if (!select) return;
    select.replaceChildren();
    const all = make('option', '', placeholder);
    all.value = '';
    select.append(all);
    [...values].sort((a, b) => a.localeCompare(b)).forEach(value => {
      const option = make('option', '', value);
      option.value = value;
      select.append(option);
    });
  }

  populateSelect(folderNode, new Set(files.map(fileFolder)), 'All folders');
  populateSelect(languageNode, new Set(files.map(file => file.language)), 'All languages');

  function renderFileList() {
    const needle = searchNode.value.trim().toLowerCase();
    const needles = needle.split(/[|,]/).map(term => term.trim()).filter(Boolean);
    const folder = folderNode?.value || '';
    const language = languageNode?.value || '';
    const matches = files.filter(file => {
      const searchable = `${file.path} ${file.role} ${file.why} ${file.whyNeeded} ${file.algorithm} ${file.declarations}`.toLowerCase();
      const textMatch = needles.length === 0 || needles.some(term => searchable.includes(term));
      return textMatch && (!folder || fileFolder(file) === folder) && (!language || file.language === language);
    });
    const fragment = document.createDocumentFragment();
    matches.forEach(file => {
      const button = make('button', `source-file${file.path === activePath ? ' active' : ''}`);
      button.type = 'button';
      button.dataset.path = file.path;
      button.setAttribute('aria-current', file.path === activePath ? 'true' : 'false');
      button.append(make('strong', '', file.path));
      button.append(make('small', '', `${file.language} · ${file.role}`));
      button.addEventListener('click', () => showFile(file.path));
      fragment.append(button);
    });
    listNode.replaceChildren(fragment);
    countNode.textContent = `${matches.length} matching ${matches.length === 1 ? 'file' : 'files'} · ${files.length} total`;
    if (matches.length === 0) listNode.append(make('p', 'source-empty', 'No files match those filters. Clear a filter or try a shorter search.'));
  }

  function updateHash(path, line = 1) {
    const hash = `#file=${encodeURIComponent(path)}&line=${line}`;
    try { history.replaceState(null, '', `${location.pathname}${location.search}${hash}`); }
    catch { /* Local-file browsers may block History API updates. */ }
  }

  function showFile(path, updateLocation = true) {
    const file = byPath.get(path);
    if (!file) return;
    activePath = path;
    renderFileList();
    detailsNode.replaceChildren();
    if (currentPathNode) currentPathNode.textContent = file.path;
    const heading = make('h2', '', file.path);
    detailsNode.append(heading);
    detailsNode.append(make('p', 'source-role', `${file.language} · ${file.role}`));

    const grid = make('div', 'source-facts');
    const mainNames = file.declarations && file.declarations !== 'No top-level function or type was detected.'
      ? file.declarations
      : ['JSON configuration', 'HTML', 'CSS'].includes(file.language)
        ? 'This file contains settings, styles, or markup; it does not declare program functions.'
        : 'No top-level function or type is listed for this file.';
    [
      ['What this file does', file.why],
      ['Why the app needs it', file.whyNeeded],
      ['Pseudocode for this file', file.algorithm],
      ['When to open or edit it', file.edit],
      ['Main names in this file', mainNames],
    ].forEach(([title, body]) => {
      const card = make('article', 'source-fact');
      const fallback = ['JSON configuration', 'HTML', 'CSS'].includes(file.language)
        ? 'This file mainly contains structured data or markup rather than named functions.'
        : 'No additional top-level function or type is listed.';
      card.append(make('strong', '', title), make('p', '', body || fallback));
      grid.append(card);
    });
    if (file.called) {
      const card = make('article', 'source-fact source-fact-wide');
      card.append(make('strong', '', 'Connections to other code'), make('p', '', file.called));
      grid.append(card);
    }
    detailsNode.append(grid);

    const editablePath = file.editableSource || file.path;
    const generated = Boolean(file.editableSource);
    const link = make('a', 'original-source-link', generated
      ? editablePath.endsWith('/')
        ? `Find editable source files in ${editablePath}`
        : `Open editable source: ${editablePath}`
      : 'Open the original file in this project');
    link.href = generated && editablePath.endsWith('/')
      ? 'medodpi-learning-course/03-files-and-change-guide.html'
      : `../${encodeURI(editablePath)}`;
    link.target = '_blank';
    link.rel = 'noopener';
    detailsNode.append(link);

    const lines = file.code.replace(/\n$/, '').split('\n');
    const fragment = document.createDocumentFragment();
    lines.forEach((source, index) => {
      const lineNumber = index + 1;
      const button = make('button', 'explained-line');
      button.type = 'button';
      button.dataset.line = String(lineNumber);
      button.setAttribute('aria-pressed', 'false');
      button.setAttribute('aria-label', `Explain ${file.path}, line ${lineNumber}`);
      button.append(make('span', 'explained-number', String(lineNumber)));
      button.append(make('span', 'explained-source', source || ' '));
      button.addEventListener('click', () => selectLine(file, lines, index));
      fragment.append(button);
    });
    codeNode.replaceChildren(fragment);
    codeNode.dataset.path = file.path;
    codeNode.dataset.source = file.code;
    if (codeSearch) codeSearch.value = '';
    updateCodeSearch();
    if (lines.length) selectLine(file, lines, 0, updateLocation, false);
    if (window.matchMedia('(max-width: 1000px)').matches) {
      detailsNode.scrollIntoView({ behavior: 'smooth', block: 'start' });
    }
  }

  function inDeclaration(lines, index, expression) {
    let depth = 0;
    let active = false;
    for (let i = 0; i <= index; i++) {
      const source = lines[i].replace(/\/\/.*$/, '');
      if (!active && expression.test(source)) active = true;
      if (active) {
        depth += (source.match(/\{/g) || []).length;
        const closingBraces = (source.match(/\}/g) || []).length - (/^\s*}\s*:\s*\{/.test(source) ? 1 : 0);
        depth -= closingBraces;
        if (depth <= 0) active = false;
      }
    }
    return active;
  }

  function describeLine(file, lines, index) {
    const line = lines[index] || '';
    const trimmed = line.trim();
    const inGoStruct = inDeclaration(lines, index, /^\s*type\s+\w+\s+struct\s*\{/);
    const inGoInterface = inDeclaration(lines, index, /^\s*type\s+\w+\s+interface\s*\{/);
    const inTSInterface = inDeclaration(lines, index, /^\s*(?:export\s+)?interface\s+\w+/);
    const inTSTypeObject = inDeclaration(lines, index, /^\s*(?:(?:export\s+)?type\s+\w+(?:<[^>]+>)?\s*=\s*\{|\}\s*:\s*\{)/);
    let insideBlockComment = false;
    lines.slice(0, index + 1).forEach(value => {
      if (value.includes('/*')) insideBlockComment = true;
      if (value.includes('*/')) insideBlockComment = false;
    });
    const priorFunction = lines.slice(0, index + 1).reverse().find(value =>
      /\bfunc\s|\bfunction\s|=>\s*\{|\bclass\s/.test(value.trim()));
    const context = priorFunction && !/^\s*(?:func|function|export\s+function)\b/.test(trimmed)
      ? ` Nearby function or component: ${priorFunction.trim()}.`
      : '';

    if (!trimmed) return 'This blank line separates related code. It improves readability and does not change program behavior.';
    if (file.editableSource && file.path.startsWith('embedded/frontend/')) {
      return `Generated browser asset: this bundled line comes from ${file.editableSource}. Read or edit that frontend source, then rebuild the embedded assets; the bundled output is not the maintainable source file.`;
    }
    if (file.language === 'CSS' && /^\s*[.#@:*][\w-]/.test(line)) return 'CSS selector or at-rule: choose which HTML elements receive the rules listed inside this block, or set a stylesheet-wide rule such as a media query.';
    if (file.language === 'CSS' && /^\s*[\w-]+\s*:\s*[^:]+;\s*$/.test(trimmed)) return 'CSS declaration: set one visual property for the elements selected above. The text before the colon is the property; the text after it is its value.';
    if (/^\/\/go:build/.test(trimmed)) return 'Build constraint: Go includes this file only when the operating system or other build condition matches the words after this tag.';
    if (/^\/\/go:embed/.test(trimmed)) return 'Embed directive: the Go compiler copies the named files into the program during a build. This line is handled by the compiler.';
    if (/^#!\//.test(trimmed)) return 'Shebang: tells the operating system which interpreter should run this script, such as Bash.';
    if (/^\/\//.test(trimmed) || /^\/\*/.test(trimmed) || insideBlockComment ||
        (['Shell', 'Windows command'].includes(file.language) && /^#/.test(trimmed))) {
      return `Comment: this text is for people reading the source; it is not executed. The file's job is: ${file.why}`;
    }
    if (/^\s*<!--/.test(trimmed)) return 'HTML comment: a note for the people maintaining this page. The browser does not display it as page content.';
    if (/^package\s/.test(trimmed)) return 'Package declaration: names the Go package. Source files in one directory normally compile together as that package.';
    if (file.language === 'HTML' && /^<\/?[A-Za-z!]/.test(trimmed)) return 'HTML element: this tag starts or ends a named part of the page. The opening tag may have attributes that set its ID, class, link, or other behavior.';
    if (file.language === 'TypeScript/TSX' && /^<\/?[A-Za-z]/.test(trimmed)) return 'JSX element: this HTML-like tag describes part of a React screen. React turns it into browser elements and uses braces for embedded TypeScript values.';
    if (file.path === 'go.mod' && /^module\s/.test(trimmed)) return 'Go module name: this is the import prefix used by packages inside the project, such as medodpi/internal/server.';
    if (file.path === 'go.mod' && /^go\s+\d/.test(trimmed)) return 'Go language version: this is the minimum Go toolchain language version the module declares.';
    if (file.path === 'go.mod' && /^toolchain\s+/.test(trimmed)) return 'Go toolchain requirement: name the Go compiler version expected for reproducible builds.';
    if (file.path === 'go.mod' && /^require\s*\(/.test(trimmed)) return 'Dependency list: the following lines name external Go libraries and the versions this module uses.';
    if (file.path === 'go.mod' && /^[A-Za-z0-9._/-]+\s+v\d/.test(trimmed)) return `Go dependency: ${trimmed.split(/\s+/)[0]} is pinned to the listed module version. An “indirect” marker means another dependency requires it.`;
    if (file.path === 'go.mod' && /^(?:replace|exclude)\s+/.test(trimmed)) return 'Go module override: change which version or source Go uses for this dependency, or prevent the listed version from being selected.';
    if (file.path === 'Makefile' && /^[A-Za-z0-9_-]+\s*:/.test(trimmed)) return 'Make target: the name before the colon is a short command. The indented recipe below runs when a developer asks make for this target.';
    if (file.language === 'Shell' && /^[A-Za-z_][A-Za-z0-9_]*=/.test(trimmed)) return 'Shell variable assignment: store the text on the right in a variable. export the variable if child processes must receive it.';
    if (file.language === 'Shell' && /^(?:\[\[|\[|test\s)/.test(trimmed)) return 'Shell condition: evaluate this file, permission, string, or numeric check. The following then/else block depends on whether it succeeds.';
    if (file.language === 'Shell' && /^(?:exit|return)\b/.test(trimmed)) return 'Shell exit: stop the script or current helper and return the listed status code to the command that started it.';
    if (file.language === 'Windows command' && /^@?echo\s+off$/i.test(trimmed)) return 'Windows command setting: turn off automatic printing of each command so the build output shows useful messages instead.';
    if (file.language === 'Windows command' && /^setlocal\b/i.test(trimmed)) return 'Windows command setting: keep environment-variable changes local to this script instead of leaving them in the caller’s shell.';
    if (file.language === 'Windows command' && /^if\s+errorlevel\b/i.test(trimmed)) return 'Windows error check: branch when the preceding command returned this exit status or a larger failure status.';
    if (file.language === 'Windows command' && /^call\s+/i.test(trimmed)) return 'Windows command: run the named command or batch file and return to this script when it finishes.';
    if (/^import\s*\(/.test(trimmed)) return 'Import group: the following lines name libraries and project packages this file uses.';
    if (/^import\b|^"[^" ]+"$/.test(trimmed)) return 'Import: makes another package available in this file. The path identifies where that package belongs.';
    let inImportBlock = false;
    for (let i = index; i >= 0; i--) {
      if (/^\s*import\b/.test(lines[i])) {
        inImportBlock = lines[i].includes('{') && !lines.slice(i + 1, index + 1).some(value => value.includes('}'));
        break;
      }
    }
    if (inImportBlock && /^[A-Za-z_$][\w$]*,?$/.test(trimmed)) return `Named import: bring ${trimmed.replace(/,$/, '')} from the module opened by the import statement above so this file can use it.`;
    if (/^type\s+\w+\s+struct\s*\{/.test(trimmed)) return 'Struct declaration: starts a record type that groups related named fields into one value. The fields below describe the data it carries.';
    if (/^type\s+\w+\s+interface\s*\{/.test(trimmed)) return 'Go interface declaration: lists methods a type must provide to be used where this interface is expected.';
    if (inGoStruct && /^[A-Z_]\w*(?:\s*,\s*[A-Z_]\w*)*\s+/.test(trimmed)) {
      const tag = trimmed.match(/`json:"([^"]+)"`/);
      const fieldNames = trimmed.match(/^([A-Z_]\w*(?:\s*,\s*[A-Z_]\w*)*)\s+/)[1].split(/\s*,\s*/).join(', ');
      return tag
        ? `Struct field${fieldNames.includes(',') ? 's' : ''}: ${fieldNames} ${fieldNames.includes(',') ? 'share' : 'stores'} a value in this record. The JSON tag uses the name “${tag[1]}” when converting it to JSON.`
        : `Struct field${fieldNames.includes(',') ? 's' : ''}: ${fieldNames} ${fieldNames.includes(',') ? 'store values' : 'stores a value'} in this record. The following type tells Go what kind of value it holds.`;
    }
    if (inGoInterface && /\w+\s*\(/.test(trimmed)) return 'Interface method requirement: any type used as this interface must provide a method with this name and compatible inputs and outputs.';
    if (/^(?:export\s+)?interface\s/.test(trimmed)) return 'TypeScript interface: describes the property names and types an object is expected to have. TypeScript checks this shape while compiling.';
    const tsShapeField = trimmed.match(/^([A-Za-z_$][\w$]*)(\?)?\s*:\s*(.+?)[;,]?$/);
    if (inTSInterface && tsShapeField) return `Interface property: ${tsShapeField[1]} has declared type ${tsShapeField[3]}. ${tsShapeField[2] ? 'The question mark means callers may omit this field.' : 'Objects using this interface must provide this field.'}`;
    if (inTSTypeObject && tsShapeField) return `Object type property: ${tsShapeField[1]} must hold a value of type ${tsShapeField[3]}. ${tsShapeField[2] ? 'The question mark means callers may omit this field.' : 'The object shape requires this field.'}`;
    if (/^type\s/.test(trimmed)) return 'Named Go type: creates a type name for the value or behavior described after the name.';
    if (/^func\s+init\s*\(/.test(trimmed)) return 'Go package initializer: init runs automatically when this package loads, before main or before another package uses it. This file may use it to register behavior.';
    const methodSignature = trimmed.match(/^func\s+\(([^)]*)\)\s*([A-Za-z_]\w*)\s*(\([^)]*\))\s*(.*)$/);
    if (methodSignature) return `Go method declaration: ${methodSignature[2]} is attached to receiver (${methodSignature[1].trim()}). Its parentheses list inputs; text after them lists any returned values.`;
    const funcSignature = trimmed.match(/^func\s+([A-Za-z_]\w*)\s*(\([^)]*\))\s*(.*)$/);
    if (funcSignature) return `Go function declaration: ${funcSignature[1]} names an operation. ${funcSignature[2]} lists its inputs; the remaining type text lists values it can return.`;
    const tsFunction = trimmed.match(/^(?:export\s+)?(?:default\s+)?(?:async\s+)?function\s+([A-Za-z_$][\w$]*)(?:<[^>\n]*>)?\s*(\([^)]*\))/);
    if (tsFunction) return `TypeScript function declaration: ${tsFunction[1]} names an operation. Its parentheses list parameters and their types. An async function returns a Promise, which represents work that finishes later.`;
    const goShortDeclaration = trimmed.match(/^([A-Za-z_$][\w$]*(?:\s*,\s*[A-Za-z_$][\w$]*)*)\s*:=\s*(.*)$/);
    if (goShortDeclaration) return `Go short declaration: evaluate ${goShortDeclaration[2]} and assign its result values to ${goShortDeclaration[1]}. Go infers types for new names; existing names may be reused, but at least one name must be new. A call may return a result and an error together.`;
    const goMultiAssignment = file.language === 'Go' && trimmed.match(/^([A-Za-z_$][\w$]*(?:\s*,\s*[A-Za-z_$][\w$]*)+)\s*=\s*(.*)$/);
    if (goMultiAssignment) return `Go multiple assignment: take the value or returned values from ${goMultiAssignment[2]} and store them in ${goMultiAssignment[1]} from left to right. This is useful when a function returns several results.`;
    const goConst = file.language === 'Go' && trimmed.match(/^const\s+([A-Za-z_]\w*)\s*(?:([\w*.[\] ]+)\s*)?=\s*(.*)$/);
    if (goConst) return `Go constant: ${goConst[1]} is a named value fixed when the program is compiled. Its value is ${goConst[3]}.`;
    const goVarValue = file.language === 'Go' && trimmed.match(/^var\s+([A-Za-z_]\w*)(?:\s+([\w*.[\] ]+?))?\s*=\s*(.*)$/);
    if (goVarValue) return `Go variable declaration: create ${goVarValue[1]}${goVarValue[2] ? ` with type ${goVarValue[2].trim()}` : ''} and assign the value of ${goVarValue[3]}.`;
    const typedVar = trimmed.match(/^var\s+([A-Za-z_$][\w$]*)\s+([\w.[\]*\[\]]+)\s*$/);
    if (typedVar) return `Go variable declaration: create ${typedVar[1]} with the explicit type ${typedVar[2]}. A newly declared variable starts with that type's zero value.`;
    const jsBinding = file.language !== 'Go' && trimmed.match(/^(?:export\s+)?(const|let|var)\s+(.+?)\s*=\s*(.*)$/);
    if (jsBinding) {
      const rule = jsBinding[1] === 'const' ? 'const prevents assigning a new value to this variable name; an object stored in it may still be mutable.' : `${jsBinding[1]} declares a variable whose value may be reassigned.`;
      return `TypeScript/JavaScript variable: ${jsBinding[2]} receives ${jsBinding[3]}. ${rule}`;
    }
    const typedBinding = /^TypeScript(?:\/|$)/.test(file.language) && trimmed.match(/^(?:export\s+)?(?:let|var|const)\s+([A-Za-z_$][\w$]*)\s*:\s*([^=;]+);?$/);
    if (typedBinding) return `Typed variable declaration: ${typedBinding[1]} is declared with type ${typedBinding[2].trim()}. TypeScript checks later assignments against that type.`;
    const goErrorCheck = trimmed.match(/^if\s+(?:[^;]+;\s*)?([A-Za-z_]\w*)\s*!=\s*nil\b/);
    if (goErrorCheck) return `Error check: test whether ${goErrorCheck[1]} contains an error. If it does, the indented block handles the failure before normal work continues.`;
    if (/^if\b/.test(trimmed)) return 'Conditional: evaluate the expression after if. Run the following block only when that expression is true.';
    if (/^}\s*else\s+if\b/.test(trimmed)) return 'Alternative condition: close the earlier branch, then test this new condition only when the earlier condition was false.';
    if (/^}\s*else\b/.test(trimmed)) return 'Alternative branch: close the earlier block and run this one when its condition was false.';
    if (/^else\s+if\b/.test(trimmed)) return 'Alternative condition: check this condition only if the earlier if condition was false.';
    if (/^else\b/.test(trimmed)) return 'Alternative branch: run this block when the preceding if condition was false.';
    if (/^}\s*(?:catch|finally)\b/.test(trimmed)) return 'Cleanup or error branch: close the preceding block and enter the catch or finally section that handles its outcome.';
    if (/^for\b/.test(trimmed) && /\brange\b/.test(trimmed)) return 'Loop over a collection: range visits its elements one by one. The blank identifier _ means the program intentionally ignores that value.';
    if (/^for\b/.test(trimmed)) return 'Loop: repeat the following block for each loop step or while its condition remains true.';
    if (/^switch\b/.test(trimmed)) return 'Switch: compare one value or condition with several cases and run the matching branch.';
    if (/^select\s*\{/.test(trimmed)) return 'Go select: wait until one of several channel operations or cancellation signals is ready, then run that case.';
    if (/^case\s+<-/.test(trimmed)) return 'Channel receive case: this select branch becomes ready when a value or stop signal arrives on the named channel.';
    if (/^case\b|^default\s*:/.test(trimmed)) return 'Branch label: marks the code that handles this case in a switch or select statement.';
    if (/^break\s*;?$/.test(trimmed)) return 'Break: stop the current loop or switch and continue with the first statement after it.';
    if (/^continue\s*;?$/.test(trimmed)) return 'Continue: skip the rest of this loop iteration and begin the next one.';
    if (/^return\b/.test(trimmed)) return 'Return: stop this function and send its result values to the caller. In Go, a function can return both a useful value and an error.';
    if (/^defer\b/.test(trimmed)) return 'Deferred cleanup: schedule this call for when the current function exits. It is often used to close a file, unlock a mutex, cancel work, or release a resource.';
    if (/^go\s/.test(trimmed)) return 'Goroutine start: run this function concurrently while the current code continues. The caller must arrange cancellation and, when needed, wait for the worker to finish.';
    if (/\bctx\.Done\(\)|\bcontext\.WithCancel\b/.test(trimmed)) return 'Context cancellation: this creates or checks the stop signal for work with a limited lifetime. A worker should exit when its owner cancels the context.';
    if (/\b(?:mutex|mu)\.(?:Lock|Unlock)\(\)/.test(trimmed)) return 'Mutex operation: Lock protects shared data while it is being changed; Unlock releases that protection. Each successful Lock needs a matching Unlock.';
    if (/\b(?:binary\.)?BigEndian\.(?:Uint16|Uint32|PutUint16|PutUint32)\b/.test(trimmed)) return 'Network byte order conversion: read or write a multi-byte number with the most-significant byte first. Check that the input or output slice contains enough bytes.';
    if (/\[\]byte|\bbytes\[\s*\w+\s*:\s*\w*\s*\]/.test(trimmed)) return 'Byte slice: this is a variable-length sequence of 8-bit values. A slice expression selects part of it; check the bounds before indexing or decoding.';
    if (/\b(?:binary\.)?BigEndian\b|\buint(?:16|32)\b/.test(trimmed)) return 'Binary data: this line handles fixed-width unsigned numbers or a byte-order choice. A byte is 8 bits; multi-byte protocol fields use the order defined by their specification.';
    if (/\b[A-Za-z_]\w*\s*:=\s*&/.test(trimmed) || /\*\w+/.test(trimmed)) return 'Pointer syntax: &x takes the address of x; *T means “pointer to T”. A pointer refers to a value stored elsewhere, so check for nil before dereferencing when nil is possible.';
    if (/\b(await|async)\b/.test(trimmed)) return 'Asynchronous browser work: await pauses this function until the Promise finishes, without blocking the browser from handling other work.';
    if (/\?\./.test(trimmed)) return 'Optional chaining: continue reading or calling this value only if the part before ?. exists; otherwise JavaScript returns undefined instead of throwing a null-property error.';
    if (/\?\?/.test(trimmed)) return 'Nullish fallback: use the value on the right only when the value on the left is null or undefined.';
    if (/^\.\.\./.test(trimmed)) return 'Spread syntax: copy the listed object properties or array items into the surrounding object or array.';
    if (/^(?:&&|\|\|)\s*/.test(trimmed)) return 'Boolean short-circuit: evaluate the right-hand condition only when needed. && needs a true left side; || needs a false left side.';
    if (/^\?\s*/.test(trimmed)) return 'Conditional expression, true branch: use the value after ? when the condition before it is true.';
    if (/^:\s*/.test(trimmed) && file.language === 'TypeScript/TSX') return 'Conditional expression, false branch: use the value after : when the condition before ? is false.';
    if (/^\.then\s*\(/.test(trimmed)) return 'Promise success handler: run this callback with the result after the earlier asynchronous operation succeeds.';
    if (/^\.catch\s*\(/.test(trimmed)) return 'Promise error handler: run this callback if the earlier asynchronous operation rejects or throws.';
    if (/^\.map\s*\(/.test(trimmed)) return 'List transformation: call this function once for each item and collect the returned values into a new list.';
    if (/^\.filter\s*\(/.test(trimmed)) return 'List filter: keep only the items for which this callback returns true.';
    if (/^\.some\s*\(/.test(trimmed)) return 'List check: return true as soon as at least one item passes this condition.';
    if (/^\.click\s*\(/.test(trimmed)) return 'Browser test action: ask Playwright to click the selected page element and wait for the action to complete.';
    if (/^\.fill\s*\(/.test(trimmed)) return 'Browser test action: enter the supplied text into the selected form control, replacing its current value.';
    if (/^\.selectOption\s*\(/.test(trimmed)) return 'Browser test action: choose the requested value in the selected HTML form control.';
    if (/^\.locator\s*\(/.test(trimmed)) return 'Browser locator: find a child element using the CSS selector or selector text in these arguments.';
    if (/^\.poll\s*\(/.test(trimmed)) return 'Polling assertion: repeatedly check the supplied asynchronous value until it matches the expectation or the timeout expires.';
    if (/^\.getBy(?:Role|Label|Text|Placeholder|TestId)\s*\(/.test(trimmed)) return 'Browser locator: find a page element by the role, label, text, placeholder, or test ID named in the arguments.';
    if (/^(?:\)\s*)?\.to(?:Be|Equal|StrictEqual|Contain|Match|HaveBeenCalled|HaveCount|BeVisible|BeHidden|BeDisabled|BeEnabled|HaveTextContent|HaveAttribute)\s*\(/.test(trimmed)) return 'Test assertion: compare the observed value or browser state with the expected value named by this matcher.';
    if (/=>/.test(trimmed)) return 'Arrow function: define a small function at this point. The expression before => lists its inputs; the code after it runs when a caller invokes it.';
    if (file.language === 'TypeScript/TSX' && /^\s*[A-Za-z_:][\w:.-]*\s*=/.test(trimmed)) return 'JSX property: pass this named attribute or event handler into the React element being opened above.';
    if (file.language === 'TypeScript/TSX' && /^(?:>|\/>\s*)$/.test(trimmed)) return 'JSX closing delimiter: finish the opening element whose properties were listed above.';
    if (/^[}\])]+\s*(?:=>\s*)?\{$/.test(trimmed)) return 'Block boundary: close the grouped expression or callback arguments above, then open the code block that follows.';
    if (file.language === 'TypeScript/TSX' && /\s/.test(trimmed) && !/[{}();=<>`\"]/.test(trimmed)) return 'JSX text: display this readable text inside the React element opened above.';
    if (/useState\s*\(/.test(trimmed)) return 'React state: this stores a value used to draw the screen. Calling the matching setter schedules a render with the new value.';
    if (/useEffect\s*\(/.test(trimmed)) return 'React effect: run side-effect work after a render, such as loading data. A returned cleanup function runs when the component or effect is removed.';
    if (/^try\s*\{/.test(trimmed)) return 'Try block: run this code and send a thrown error to the following catch block.';
    if (/^catch\s*(?:\([^)]*\))?\s*\{/.test(trimmed)) return 'Catch block: handle an error thrown by the preceding try block. It prevents this local failure from skipping all later error handling.';
    if (/^finally\s*\{/.test(trimmed)) return 'Finally block: run this cleanup after the try/catch path whether the operation succeeded or failed.';
    if (/^}\s*finally\s*\{/.test(trimmed)) return 'Finally block: close the preceding try/catch section, then run this cleanup whether the operation succeeded or failed.';
    if (/^throw\s/.test(trimmed)) return 'Throw: stop the current operation and pass an error to the nearest catch block or caller.';
    if (/^panic\s*\(/.test(trimmed)) return 'Go panic: stop normal execution in this goroutine and begin stack unwinding. Use this only for an unrecoverable programming condition, not ordinary input errors.';
    if (/^source\s+/.test(trimmed)) return 'Shell source command: run another shell file in this same process so its variables and helper functions become available here.';
    if (/^set\s+-/.test(trimmed)) return 'Shell safety settings: configure how the script reacts to failed commands, unset variables, and errors inside pipelines.';
    if (/^trap\s/.test(trimmed)) return 'Shell trap: run the named cleanup or signal handler when this script exits or receives the listed signal.';
    if (/^export\s+/.test(trimmed)) return 'Shell export: place this variable in the environment inherited by child processes.';
    if (/^cd\s+/.test(trimmed)) return 'Shell directory change: make the following relative paths and commands run from the selected folder.';
    if (file.language === 'Shell') {
      const command = trimmed.match(/^([A-Za-z_][\w.-]*)(?:\s+(.+))?$/);
      if (command) return `Shell command: run ${command[1]}${command[2] ? ` with the arguments ${command[2]}` : ''}. The command’s exit status controls later error handling.`;
    }
    if (/\b(?:http\.)?HandleFunc\(/.test(trimmed)) return 'HTTP route registration: connect a URL pattern to the handler function that should process matching requests.';
    if (/\bt\.(?:Fatal|Fatalf|Error|Errorf|FailNow|Skip|Skipf)\s*\(/.test(trimmed)) return 'Go test assertion: report a failed expectation to the test runner. Fatal and FailNow stop this test immediately; Error records the failure and lets the test continue.';
    if (/\bhttp\.Error\s*\(/.test(trimmed)) return 'HTTP error response: write an error message and status code to the browser or API client.';
    if (/\.WriteHeader\s*\(/.test(trimmed)) return 'HTTP status response: set the response status code before writing the body.';
    if (/\.Header\(\)\.Set\s*\(/.test(trimmed)) return 'HTTP header: add or replace a named request or response header with the supplied value.';
    if (/\bexpect\s*\(/.test(trimmed)) return 'Test assertion: choose the actual value that the following matcher compares with an expected value.';
    if (/\.(?:toBe|toEqual|toStrictEqual|toContain|toMatch|toHaveBeenCalled|toBeVisible|toBeHidden|toBeDisabled|toBeEnabled|toHaveTextContent|toHaveAttribute)\s*\(/.test(trimmed)) return 'Test assertion: compare the observed value or browser state with the expected value named by this matcher.';
    if (/\bjson\.(?:NewEncoder|NewDecoder|Marshal|Unmarshal)\b/.test(trimmed)) return 'JSON conversion: turn Go values into JSON text for a response, or decode JSON text into Go values.';
    if (/\b(?:append|copy|len|cap|make|new)\(/.test(trimmed)) return 'Go built-in operation: append adds items, copy transfers items, len counts them, cap reports slice capacity, make initializes slices/maps/channels, and new allocates a zero-valued object.';
    if (/\b(?:strconv|strings|fmt)\.(?:Atoi|TrimPrefix|HasPrefix|Sprintf|Errorf)\(/.test(trimmed)) return 'Text helper: this standard-library call parses, compares, or formats text. If it returns an error, check that error before using its result.';
    if (/\b[A-Za-z_]\w*\s*\+=/.test(trimmed)) return 'Update a running value: x += y means x = x + y. It adds the right-hand value to the current left-hand value.';
    if (/^\w+\+\+$/.test(trimmed)) return 'Increment: add one to this counter. For example, i++ means i = i + 1.';
    if (/^\w+--$/.test(trimmed)) return 'Decrement: subtract one from this counter. For example, i-- means i = i - 1.';
    if (inGoStruct && /^[a-z_]\w*\s+/.test(trimmed)) return 'Unexported Go struct field: this record stores the named value inside its own package. A lowercase first letter keeps the field private to that package.';
    if (file.language === 'JSON configuration') {
      if (/^\[\s*$/.test(trimmed)) return 'JSON array: start a list of values. The comma-separated entries below belong to this list until its closing bracket.';
      if (/^\{\s*$/.test(trimmed)) return 'JSON object: start one record whose following key/value pairs describe a configuration item.';
      if (/^\]\s*,?$/.test(trimmed)) return 'JSON closing bracket: end the current list of values.';
      if (/^\}\s*,?$/.test(trimmed)) return 'JSON closing brace: finish the current object record.';
      const property = trimmed.match(/^"([^"\\]+)"\s*:\s*(.*?)(?:,)?$/);
      if (property) return `JSON property “${property[1]}”: the value on the right records this named fact in the current object. Here the value is ${property[2]}.`;
      const stringValue = trimmed.match(/^"((?:\\.|[^"\\])*)"\s*,?$/);
      if (stringValue) return `JSON string item: “${stringValue[1]}” is a text value in the list or field opened above.`;
      if (/^(?:-?\d+(?:\.\d+)?|true|false|null)\s*,?$/.test(trimmed)) return `JSON value: ${trimmed.replace(/,$/, '')} is a number, Boolean, or null entry in the current object or list.`;
    }
    if (/^\s*["{\[]/.test(line) && /[:,]/.test(trimmed)) return 'Structured data or configuration: this line names a key and supplies a value that the application or tool reads.';
    const objectProperty = trimmed.match(/^(?:"([^"\\]+)"|([A-Za-z_$][\w$-]*))\s*:\s*(.*?)[,;]?$/);
    if (objectProperty) return `Property entry: “${objectProperty[1] || objectProperty[2]}” supplies or describes a named object field. Read the value after the colon to see the data or callback assigned here.`;
    if (/^}\s*\(\s*\)\s*;?$/.test(trimmed)) return 'Immediately invoked function: close the function body, then call that function now. This pattern is often used to keep helper variables local.';
    if (/^[}\])\s]+[,;]*$/.test(trimmed)) return 'Closing delimiter: ends the block, list, call, or grouped expression opened above. Match each brace, bracket, or parenthesis with its opening symbol.';
    if (/^\s*[A-Za-z_$][\w$.[\]]*\s*=/.test(trimmed)) return 'Assignment: evaluate the expression on the right, then store that value in the variable or field on the left.';
    const call = trimmed.match(/^([A-Za-z_$][\w$.[\]]*)\s*\(/);
    if (call) return `Function or method call: ask ${call[1]} to perform the operation named by the call. Values inside the parentheses are its arguments.${context}`;
    if (/\.Encode\(|\.Decode\(|JSON\.stringify|\.json\(\)/.test(trimmed)) return 'Data conversion: convert a structured value to or from JSON, the text format used by the browser API.';
    return `This line is part of the code that implements this file’s purpose: ${file.why} Read it with the preceding values and surrounding condition in mind.`;
  }

  function selectLine(file, lines, index, updateLocation = true, scrollNote = true) {
    const button = codeNode.querySelector(`[data-line="${index + 1}"]`);
    codeNode.querySelectorAll('.explained-line.active').forEach(line => {
      line.classList.remove('active');
      line.setAttribute('aria-pressed', 'false');
    });
    if (button) {
      button.classList.add('active');
      button.setAttribute('aria-pressed', 'true');
    }
    noteNode.replaceChildren();
    noteNode.append(make('h3', '', `Line ${index + 1} · ${file.path}`));
    noteNode.append(make('code', 'selected-source', lines[index] || '(blank line)'));
    noteNode.append(make('p', '', describeLine(file, lines, index)));
    noteNode.append(make('p', 'note-file-purpose', `File purpose: ${file.why}`));
    if (updateLocation) updateHash(file.path, index + 1);
    if (scrollNote && window.matchMedia('(max-width: 1000px)').matches) {
      noteNode.scrollIntoView({ behavior: 'smooth', block: 'nearest' });
    }
  }

  function updateCodeSearch() {
    if (!codeSearch || !codeSearchStatus) return;
    const query = codeSearch.value.trim().toLowerCase();
    const lines = [...codeNode.querySelectorAll('.explained-line')];
    searchMatches = query ? lines.filter(line => line.querySelector('.explained-source').textContent.toLowerCase().includes(query)) : [];
    searchPosition = searchMatches.length ? 0 : -1;
    lines.forEach(line => line.classList.remove('find-match', 'find-current'));
    searchMatches.forEach(line => line.classList.add('find-match'));
    if (searchMatches.length) {
      searchMatches[0].classList.add('find-current');
      searchMatches[0].click();
    }
    codeSearchStatus.textContent = !query ? 'Search within this file' :
      `${searchMatches.length} ${searchMatches.length === 1 ? 'match' : 'matches'}${searchMatches.length ? ' · press Enter for next' : ''}`;
  }

  function nextCodeMatch() {
    if (!searchMatches.length) return;
    searchMatches[searchPosition]?.classList.remove('find-current');
    searchPosition = (searchPosition + 1) % searchMatches.length;
    const line = searchMatches[searchPosition];
    line.classList.add('find-current');
    line.click();
    line.scrollIntoView({ block: 'center', behavior: 'smooth' });
  }

  searchNode.addEventListener('input', renderFileList);
  folderNode?.addEventListener('change', renderFileList);
  languageNode?.addEventListener('change', renderFileList);
  codeSearch?.addEventListener('input', updateCodeSearch);
  codeSearch?.addEventListener('keydown', event => {
    if (event.key === 'Enter') { event.preventDefault(); nextCodeMatch(); }
  });
  copyButton?.addEventListener('click', async () => {
    const file = byPath.get(codeNode.dataset.path);
    if (!file) return;
    try {
      await navigator.clipboard.writeText(file.code);
      copyButton.textContent = 'Copied source';
      window.setTimeout(() => { copyButton.textContent = 'Copy this file'; }, 1400);
    } catch {
      codeSearchStatus.textContent = 'Clipboard access is unavailable here. Select the code and copy it manually.';
    }
  });

  renderFileList();
  const initialQuery = new URLSearchParams(location.search).get('q') || '';
  if (initialQuery) {
    searchNode.value = initialQuery;
    renderFileList();
  }
  const initialPath = new URLSearchParams(location.hash.slice(1).replace(/^file=/, 'file=')).get('file');
  const initialLine = Number(new URLSearchParams(location.hash.slice(1).replace(/^file=/, 'file=')).get('line')) || 1;
  if (initialPath && byPath.has(initialPath)) {
    showFile(initialPath, false);
    const file = byPath.get(initialPath);
    const lines = file.code.replace(/\n$/, '').split('\n');
    selectLine(file, lines, Math.min(initialLine - 1, lines.length - 1), false);
  } else if (files.length) {
    const firstVisible = listNode.querySelector('.source-file')?.dataset.path;
    showFile(firstVisible || files[0].path);
  }
})();
