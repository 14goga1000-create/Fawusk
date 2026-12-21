/* Fawusk alpha 0.14 — local web UI for the Linux build (no external assets). */
(function () {
  'use strict';

  var TOKEN = new URLSearchParams(location.search).get('t') || '';
  var START_PATH = new URLSearchParams(location.search).get('p') || '';
  try { sessionStorage.setItem('fawusk_token', TOKEN); } catch (e) {}

  var I18N = {
    ru: {
    settingsTabGeneral: 'Основные',
    settingsTabUpdates: 'Проверить на наличие обновлений',
    updCurrent: 'Текущая версия: ',
    updNote: 'Проверка обновлений выполняется при запуске. Если выбрать «Позже», напоминание появится через 3 дня или раньше, если выйдет новая версия.',
    updCheckBtn: 'Проверить обновления',
    updChecking: 'Проверка…',
    updLatest: 'У вас установлена последняя версия: ',
    updAvailable: 'Доступна новая версия: ',
    updFailed: 'Не удалось проверить обновления: ',
    updUpdate: 'Обновить',
    updLater: 'Позже',
    updTitle: 'Обновление Fawusk',
    updPrompt: 'Хотите обновить Fawusk до {v}?',
      settings: 'Настройки', quit: 'Выход', open: 'Открыть…', go: 'Перейти', up: 'Вверх',
      report: 'Отчёт…', format: 'Формат архива', level: 'Сжатие', output: 'Сохранить архив как',
      browse: 'Обзор…', pack: 'Упаковать', dest: 'Куда распаковать (новая папка)', unpackAll: 'Распаковать всё…',
      unpackSel: 'Распаковать выбранное', colName: 'Имя', colSize: 'Размер', colDate: 'Дата изменения',
      fmtFaw3: 'FAW 3 · рекомендуемый', fmtFaw2: 'FAW 2 · классический', fmtFaw1: 'FAW 1 · совместимость', fmtZip: 'ZIP · совместимый',
      lvlFast: 'Быстрый', lvlGood: 'Хороший', lvlMax: 'Максимальный',
      welcomeTitle: 'Откройте файл или папку', welcomeHint: 'Локальный интерфейс Fawusk работает только на этом компьютере (127.0.0.1).',
      plainFile: 'Обычный файл', plainFileHint: 'Двойной клик по пути откроет его через системное приложение; ниже можно упаковать файл в архив.',
      emptyDir: 'Папка пуста', emptyArchiveDir: 'В этой папке архива нет файлов', notScanned: 'Архив не прочитан',
      reading: 'Чтение и проверка…', avIntro: 'CustomAV · проверка при открытии и создании архива', avIntroSub: 'Статический анализ без запуска файлов. Угрозы ищутся по понятным правилам, а не «на глаз».',
      rows: 'элементов', sel: 'выбрано', footL: 'Windows-версия ставится установщиком; на Linux это локальный веб-интерфейс в браузере.', footR: 'Альфа: тестируйте на копиях файлов',
      scannedN: 'Проверено записей: {n}',
      coverage: 'Покрытие', full: 'полное', partial: 'частичное', none: 'нет', clear: 'Угрозы не обнаружены', review: 'Требуется проверка', blocked: 'Заблокировано', incomplete: 'Проверка неполная', test: 'Тестовая сигнатура EICAR',
      permitted: 'Просмотр и распаковка разрешены', denied: 'Операции заблокированы CustomAV — откройте отчёт', lockHint: 'Распаковка и просмотр недоступны: CustomAV не разрешил операции с этим архивом. Подробности — в отчёте.',
      reportTitle: 'Отчёт CustomAV', close: 'Закрыть', downloadJson: 'Скачать JSON-отчёт', verdict: 'Вердикт', score: 'Баллы', format2: 'Контейнер', archiveSize: 'Размер архива', files: 'Файлы', coverage2: 'Покрытие проверки', state: 'Состояние', sha: 'SHA-256 архива', findings: 'Находки', noFindings: 'Положительных признаков по установленным правилам не найдено.', filesTable: 'Записи', fileCol: 'Путь', stateCol: 'Состояние', coverCol: 'Покрытие', sizeCol: 'Размер', limits: 'Ограничения', legend: 'Зелёный статус — «угрозы не обнаружены» по правилам CustomAV, а не гарантия отсутствия вирусов. Это не антивирус и не песочница.',
      moreFiles: 'Показаны первые {n} записей; полный список — в JSON-отчёте.', truncated: 'Отчёт сокращён (report_truncated).',
      browserOpen: 'Открыть файл или архив', browserDir: 'Выберите папку', browserSave: 'Сохранить как', browserUnpack: 'Где создать новую папку с результатом?',
      choose: 'Выбрать', chooseFolder: 'Выбрать эту папку', save: 'Сохранить', cancel: 'Отмена', fileName: 'Имя файла', emptyFolder: 'Пустая папка', upFolder: 'Наверх',
      packConfirmTitle: 'Упаковка архива', source: 'Источник', sourceSel: 'Выделенные элементы: {n}', sourceCur: 'Текущий путь', formatW: 'Формат', levelW: 'Сжатие', outputW: 'Файл', skipScan: 'Пропустить проверку CustomAV при создании', skipWarn: 'Флажок выключен по умолчанию. Пропуск — на свой риск, только для этой упаковки: содержимое не будет проверено перед сохранением. При последующем открытии и распаковке проверка останется включённой. Проверки путей, лимитов и целостности не отключаются.',
      skipWarn2: 'Архив будет создан без антивирусной проверки содержимого. Это не значит, что он безопасен.', packRisk: 'Упаковать без проверки (на свой риск)', packGo: 'Упаковать',
      packing: 'Упаковка и проверка CustomAV…', unpacking: 'Распаковка и проверка CustomAV…', previewing: 'Извлечение выбранного файла…', loading: 'Загрузка…',
      packed: 'Архив создан', unpackedOk: 'Распаковано в новую папку', previewOpened: 'Файл передан браузеру (без запуска на компьютере)', copied: 'Скопировано',
      settingsTitle: 'Настройки', language: 'Язык', cpu: 'Лимит потоков CPU', mem: 'Бюджет памяти', auto: 'Авто (до 4)', saveS: 'Сохранить', saved: 'Настройки сохранены',
      noteRes: 'Мягкий бюджет памяти Go и число codec-потоков; это не жёсткий лимит всей памяти процесса. Безопасность CustomAV не отключается.',
      pathPh: 'Путь к файлу, папке или архиву', outPh: 'Путь нового архива', destPh: 'Путь новой папки', fnamePh: 'Имя архива',
      quitTitle: 'Закрыть Fawusk?', quitText: 'Локальный веб-интерфейс будет остановлен. Эту вкладку можно закрыть.', quitYes: 'Остановить', stopped: 'Fawusk остановлен. Вкладку можно закрыть.',
      errOpen: 'Не удалось открыть', errEmpty: 'Укажите путь', fmtZipExt: '.zip', fmtFawExt: '.faw',
      kb: 'КБ', mb: 'МБ', gb: 'ГБ', tiny: '<0,01 КБ', dash: '—',
      unpackTitle: 'Распаковка', confirm: 'Подтвердить', noSel: 'Выберите файлы или папки для распаковки', done: 'Готово',
      entriesErr: 'Каталог архива прочитан с ошибкой: '
    },
    en: {
    settingsTabGeneral: 'General',
    settingsTabUpdates: 'Check for updates',
    updCurrent: 'Current version: ',
    updNote: 'Updates are checked on startup. If you choose Later, the reminder will appear in 3 days or earlier if a new version is released.',
    updCheckBtn: 'Check now',
    updChecking: 'Checking…',
    updLatest: 'You have the latest version: ',
    updAvailable: 'New version available: ',
    updFailed: 'Failed to check for updates: ',
    updUpdate: 'Update',
    updLater: 'Later',
    updTitle: 'Fawusk update',
    updPrompt: 'Do you want to update Fawusk to {v}?',
      settings: 'Settings', quit: 'Quit', open: 'Open…', go: 'Go', up: 'Up',
      report: 'Report…', format: 'Archive format', level: 'Compression', output: 'Save archive as',
      browse: 'Browse…', pack: 'Pack', dest: 'Extract to (new folder)', unpackAll: 'Extract all…',
      unpackSel: 'Extract selected', colName: 'Name', colSize: 'Size', colDate: 'Modified',
      fmtFaw3: 'FAW 3 · recommended', fmtFaw2: 'FAW 2 · classic', fmtFaw1: 'FAW 1 · compatible', fmtZip: 'ZIP · compatible',
      lvlFast: 'Fast', lvlGood: 'Good', lvlMax: 'Maximum',
      welcomeTitle: 'Open a file or folder', welcomeHint: 'The local Fawusk interface works on this computer only (127.0.0.1).',
      plainFile: 'Plain file', plainFileHint: 'Double-click the path to open it with a system application; below you can pack the file into an archive.',
      emptyDir: 'Folder is empty', emptyArchiveDir: 'No files in this archive folder', notScanned: 'Archive not read',
      reading: 'Reading and scanning…', avIntro: 'CustomAV · scanning on archive open and creation', avIntroSub: 'Static analysis without running files. Threats are matched by explainable rules, not guessed.',
      rows: 'items', sel: 'selected', footL: 'The Windows build has an installer; on Linux this is a local web interface in your browser.', footR: 'Alpha: test on copies of important files',
      scannedN: 'Scanned entries: {n}',
      coverage: 'Coverage', full: 'full', partial: 'partial', none: 'none', clear: 'No threats detected', review: 'Manual review needed', blocked: 'Blocked', incomplete: 'Scan incomplete', test: 'EICAR test signature',
      permitted: 'Preview and extraction are allowed', denied: 'Blocked by CustomAV — open the report', lockHint: 'Extraction and preview are unavailable: CustomAV did not permit operations on this archive. See the report.',
      reportTitle: 'CustomAV report', close: 'Close', downloadJson: 'Download JSON report', verdict: 'Verdict', score: 'Score', format2: 'Container', archiveSize: 'Archive size', files: 'Files', coverage2: 'Scan coverage', state: 'State', sha: 'Archive SHA-256', findings: 'Findings', noFindings: 'No positive indicators found by the configured rules.', filesTable: 'Entries', fileCol: 'Path', stateCol: 'State', coverCol: 'Coverage', sizeCol: 'Size', limits: 'Limitations', legend: 'Green means “no threats detected” by CustomAV rules, not a virus-free guarantee. This is not an antivirus or a sandbox.',
      moreFiles: 'Showing the first {n} entries; the full list is in the JSON report.', truncated: 'Report truncated (report_truncated).',
      browserOpen: 'Open file or archive', browserDir: 'Choose a folder', browserSave: 'Save as', browserUnpack: 'Where to create the new extracted folder?',
      choose: 'Choose', chooseFolder: 'Choose this folder', save: 'Save', cancel: 'Cancel', fileName: 'File name', emptyFolder: 'Empty folder', upFolder: 'Up',
      packConfirmTitle: 'Pack archive', source: 'Source', sourceSel: 'Selected items: {n}', sourceCur: 'Current path', formatW: 'Format', levelW: 'Compression', outputW: 'File', skipScan: 'Skip CustomAV scan when creating this archive', skipWarn: 'Unchecked by default. Skipping is at your own risk and only for this packing: the content will not be scanned before saving. Opening and extraction later will still scan it. Path, limit and integrity checks stay enabled.',
      skipWarn2: 'The archive will be created without an antivirus scan of its content. That does not mean it is safe.', packRisk: 'Pack without scanning (at my own risk)', packGo: 'Pack',
      packing: 'Packing and CustomAV scan…', unpacking: 'Extracting and CustomAV scan…', previewing: 'Extracting the selected file…', loading: 'Loading…',
      packed: 'Archive created', unpackedOk: 'Extracted into a new folder', previewOpened: 'File passed to the browser (not executed on this computer)', copied: 'Copied',
      settingsTitle: 'Settings', language: 'Language', cpu: 'CPU thread limit', mem: 'Memory budget', auto: 'Auto (up to 4)', saveS: 'Save', saved: 'Settings saved',
      noteRes: 'Soft Go memory budget and codec worker count; not a hard limit of the whole process memory. CustomAV safety cannot be disabled.',
      pathPh: 'Path to a file, folder or archive', outPh: 'Path of the new archive', destPh: 'Path of the new folder', fnamePh: 'Archive name',
      quitTitle: 'Close Fawusk?', quitText: 'The local web interface will stop. You can close this tab.', quitYes: 'Stop', stopped: 'Fawusk stopped. You can close this tab.',
      errOpen: 'Cannot open', errEmpty: 'Enter a path', fmtZipExt: '.zip', fmtFawExt: '.faw',
      kb: 'KB', mb: 'MB', gb: 'GB', tiny: '<0.01 KB', dash: '—',
      unpackTitle: 'Extraction', confirm: 'Confirm', noSel: 'Select files or folders to extract', done: 'Done',
      entriesErr: 'Archive catalogue read error: '
    }
  };

  var S = {
    lang: 'RU', version: '', home: '', settings: { cpu: 0, memory_mib: 512 },
    kind: '', path: '', listing: null, entries: [], prefix: '', av: null, entriesError: '', fileInfo: null,
    sel: new Set(), sort: { col: 'name', desc: false }, busy: false, outTouched: false, fmtTouched: false
  };

  function t(k, vars) {
    var d = I18N[S.lang] || I18N.ru;
    var s = (d[k] !== undefined ? d[k] : (I18N.ru[k] !== undefined ? I18N.ru[k] : k));
    if (vars) { for (var v in vars) s = s.split('{' + v + '}').join(String(vars[v])); }
    return s;
  }
  function $(id) { return document.getElementById(id); }
  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; });
  }
  function api(path, body) {
    var opt = { method: body === undefined ? 'GET' : 'POST', headers: { 'X-Fawusk-Token': TOKEN } };
    if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
    return fetch(path, opt).then(function (r) {
      return r.json().catch(function () { return { ok: false, error: r.statusText }; }).then(function (j) {
        if (!r.ok) { throw new Error(j && j.error ? j.error : r.statusText); }
        return j;
      });
    });
  }
  function busy(on, text) {
    S.busy = on;
    $('busy').classList.toggle('hidden', !on);
    $('busyText').textContent = text || '';
  }
  function toast(msg, kind) {
    var el = document.createElement('div');
    el.className = 'toast' + (kind ? ' ' + kind : '');
    el.textContent = msg;
    $('toasts').appendChild(el);
    setTimeout(function () { el.style.opacity = '0'; el.style.transition = 'opacity .3s'; setTimeout(function () { el.remove(); }, 320); }, kind === 'err' ? 6500 : 3800);
  }
  function joinPath(dir, name) {
    if (!dir) return name;
    var last = dir[dir.length - 1];
    var sep = (dir.indexOf('\\') >= 0 && dir.indexOf('/') < 0) ? '\\' : '/';
    if (last === '/' || last === '\\') return dir + name;
    return dir + sep + name;
  }
  function dirname(p) {
    var i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
    if (i < 0) return '.';
    if (i === 0) return p[0];
    return p.slice(0, i);
  }
  function basename(p) { var i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\')); return i < 0 ? p : p.slice(i + 1); }
  function extOf(p) { var b = basename(p); var i = b.lastIndexOf('.'); return i > 0 ? b.slice(i).toLowerCase() : ''; }

  function fmtBytes(n, known) {
    if (!known) return '—';
    n = Number(n) || 0;
    if (n === 0) return '0 ' + t('kb');
    var unit = 1024, label = t('kb');
    if (n >= 1073741824) { unit = 1073741824; label = t('gb'); }
    else if (n >= 1048576) { unit = 1048576; label = t('mb'); }
    if (n < 11) return t('tiny');
    var s = (n / unit).toFixed(2);
    if (S.lang === 'RU') s = s.replace('.', ',');
    return s + ' ' + label;
  }
  function fmtDate(ts, known) {
    if (!known || !ts) return '—';
    var d = new Date(ts * 1000);
    function p(x) { return (x < 10 ? '0' : '') + x; }
    return p(d.getDate()) + '.' + p(d.getMonth() + 1) + '.' + d.getFullYear() + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
  }
  function iconFor(kind) {
    var m = { folder: 'i-folder', archive: 'i-archive', image: 'i-image', video: 'i-video', audio: 'i-audio', pdf: 'i-pdf', code: 'i-code', document: 'i-doc', spreadsheet: 'i-doc', presentation: 'i-doc', application: 'i-app', text: 'i-text', font: 'i-file', data: 'i-file', file: 'i-file' };
    return m[kind] || 'i-file';
  }
  function iconHTML(kind) { return '<svg class="ico"><use href="#' + iconFor(kind) + '"/></svg>'; }

  function applyI18n() {
    document.documentElement.lang = S.lang === 'RU' ? 'ru' : 'en';
    var nodes = document.querySelectorAll('[data-i18n]');
    for (var i = 0; i < nodes.length; i++) { nodes[i].textContent = t(nodes[i].getAttribute('data-i18n')); }
    $('ver').textContent = S.version;
    $('lang').value = S.lang;
    $('pathInput').placeholder = t('pathPh');
    $('packOut').placeholder = t('outPh');
    $('unpackDest').placeholder = t('destPh');
    $('footL').textContent = t('footL');
    $('footR').textContent = t('footR');
    $('btnSettings').textContent = t('settings');
    $('btnQuit').textContent = t('quit');
  }

  function archiveChildren(entries, prefix) {
    var rows = {}, order = [];
    for (var i = 0; i < entries.length; i++) {
      var a = entries[i];
      if (a.name.indexOf(prefix) !== 0) continue;
      var rel = a.name.slice(prefix.length);
      if (!rel) continue;
      var k = rel.indexOf('/');
      if (k >= 0) {
        var key = prefix + rel.slice(0, k);
        if (!rows[key]) { rows[key] = { name: key, dir: true, size_known: false, date_known: false, kind: 'folder', key: key }; order.push(key); }
      } else {
        var key2 = a.name;
        var row = { name: a.name, dir: !!a.dir, size: a.size, size_known: !!a.size_known, modified: a.modified, date_known: !!a.date_known, kind: a.kind || (a.dir ? 'folder' : 'file'), key: key2 };
        rows[key2] = row; order.push(key2);
      }
    }
    var out = [];
    for (var j = 0; j < order.length; j++) out.push(rows[order[j]]);
    return out;
  }

  function currentRows() {
    var rows = [];
    if (S.kind === 'dir' && S.listing) {
      rows = S.listing.entries.map(function (e) {
        return { name: e.name, path: e.path, dir: !!e.dir, size: e.size, size_known: !!e.size_known, modified: e.modified, date_known: !!e.date_known, kind: e.kind || (e.dir ? 'folder' : 'file'), key: e.path };
      });
    } else if (S.kind === 'archive') {
      rows = archiveChildren(S.entries, S.prefix);
    }
    var col = S.sort.col;
    rows.sort(function (a, b) {
      if (a.dir !== b.dir) return a.dir ? -1 : 1;
      var c = 0;
      if (col === 'size') {
        if (a.size_known !== b.size_known) return a.size_known ? -1 : 1;
        c = (a.size || 0) - (b.size || 0);
      } else if (col === 'date') {
        if (a.date_known !== b.date_known) return a.date_known ? -1 : 1;
        c = (a.modified || 0) - (b.modified || 0);
      }
      if (c === 0) c = a.name.toLowerCase() < b.name.toLowerCase() ? -1 : (a.name.toLowerCase() > b.name.toLowerCase() ? 1 : 0);
      return S.sort.desc ? -c : c;
    });
    return rows;
  }

  function renderCrumbs() {
    var c = $('crumbs');
    if (S.kind === 'dir' && S.listing) {
      var parts = S.listing.path.split('/').filter(Boolean);
      var html = '<button data-dir="/">/</button>';
      var acc = '';
      parts.forEach(function (p, i) {
        acc += '/' + p;
        if (i === parts.length - 1) html += '<span class="cur">' + esc(p) + '</span>';
        else html += '<span class="sep">›</span><button data-dir="' + esc(acc) + '">' + esc(p) + '</button>';
      });
      c.innerHTML = html;
      return;
    }
    if (S.kind === 'archive') {
      var html2 = '<button data-prefix="">' + esc(basename(S.path)) + '</button>';
      if (S.prefix) {
        var segs = S.prefix.replace(/\/$/, '').split('/');
        var pre = '';
        segs.forEach(function (p, i) {
          pre += p + '/';
          if (i === segs.length - 1) html2 += '<span class="sep">›</span><span class="cur">' + esc(p) + '</span>';
          else html2 += '<span class="sep">›</span><button data-prefix="' + esc(pre) + '">' + esc(p) + '</button>';
        });
      }
      c.innerHTML = html2;
      return;
    }
    c.innerHTML = '<span class="cur">' + esc(S.path ? basename(S.path) : 'Fawusk') + '</span>';
  }

  function stateKey() {
    if (S.kind !== 'archive') return 'info';
    if (!S.av) return 'incomplete';
    var st = S.av.state;
    if (st === 'blocked') return 'blocked';
    if (st === 'test' || st === 'review') return st;
    if (st === 'clear') return 'clear';
    return 'incomplete';
  }

  function renderStatus() {
    var card = $('statusCard');
    card.classList.remove('hidden', 'clear', 'review', 'test', 'blocked', 'incomplete', 'info');
    var st = stateKey();
    if (st !== 'info') card.classList.add(st);
    var title = $('statusTitle'), sub = $('statusSub');
    $('btnReport').classList.toggle('hidden', !(S.kind === 'archive' && S.av));
    if (S.kind !== 'archive') {
      title.textContent = t('avIntro');
      sub.textContent = t('avIntroSub');
      return;
    }
    if (!S.av) { title.textContent = t('notScanned'); sub.textContent = ''; return; }
    title.textContent = S.av.label || t(st);
    var n = (S.av.files || []).length;
    var cov = S.av.coverage_line ? ' · ' + S.av.coverage_line : '';
    sub.textContent = t('scannedN', { n: n }) + cov;
  }

  function renderTable() {
    var rows = currentRows();
    var tb = $('rows'), empty = $('empty');
    var listMeta = $('listMeta');
    var total = rows.length;
    var selCount = 0;
    S.sel.forEach(function (k) { for (var i = 0; i < rows.length; i++) if (rows[i].key === k) { selCount++; break; } });
    listMeta.textContent = total ? (total + ' ' + t('rows') + (selCount ? ' · ' + selCount + ' ' + t('sel') : '')) : '';
    $('arrName').textContent = S.sort.col === 'name' ? (S.sort.desc ? '▼' : '▲') : '';
    $('arrSize').textContent = S.sort.col === 'size' ? (S.sort.desc ? '▼' : '▲') : '';
    $('arrDate').textContent = S.sort.col === 'date' ? (S.sort.desc ? '▼' : '▲') : '';
    if (S.kind === '') {
      tb.innerHTML = '';
      empty.classList.remove('hidden');
      $('emptyTitle').textContent = t('welcomeTitle');
      $('emptyHint').textContent = t('welcomeHint');
      return;
    }
    if (S.kind === 'file') {
      tb.innerHTML = '';
      empty.classList.remove('hidden');
      $('emptyTitle').textContent = t('plainFile');
      $('emptyHint').textContent = t('plainFileHint');
      return;
    }
    if (!total) {
      tb.innerHTML = '';
      empty.classList.remove('hidden');
      if (S.kind === 'dir') { $('emptyTitle').textContent = t('emptyDir'); $('emptyHint').textContent = ''; }
      else { $('emptyTitle').textContent = t('emptyArchiveDir'); $('emptyHint').textContent = (S.prefix ? '' : (S.entriesError ? t('entriesErr') + S.entriesError : '')); }
      return;
    }
    empty.classList.add('hidden');
    var html = '';
    for (var i = 0; i < rows.length; i++) {
      var r = rows[i];
      var sel = S.sel.has(r.key) ? ' sel' : '';
      html += '<tr class="' + sel.trim() + '" data-key="' + esc(r.key) + '">' +
        '<td class="col-name"><div class="cell-name">' + iconHTML(r.kind) + '<span class="nm" title="' + esc(r.name) + '">' + esc(r.name) + '</span></div></td>' +
        '<td class="col-size">' + esc(r.dir ? '—' : fmtBytes(r.size, r.size_known)) + '</td>' +
        '<td class="col-date">' + esc(fmtDate(r.modified, r.date_known)) + '</td></tr>';
    }
    tb.innerHTML = html;
  }

  function defaultOutput() {
    var base;
    if (S.kind === 'dir') base = basename(S.path.replace(/\/$/, '')) || 'Fawusk-archive';
    else { base = basename(S.path); var e = extOf(base); if (e) base = base.slice(0, base.length - e.length); }
    var ext = $('format').value === 'zip' ? '.zip' : '.faw';
    return joinPath(dirname(S.path), base + ext);
  }
  function suggestUnpackName() {
    var b = basename(S.path); var e = extOf(b); if (e) b = b.slice(0, b.length - e.length);
    return joinPath(dirname(S.path), b + '-unpacked');
  }

  function renderActions() {
    var act = $('actions'), pack = $('packPanel'), unpack = $('unpackPanel'), lock = $('lockHint');
    pack.classList.add('hidden'); unpack.classList.add('hidden'); lock.classList.add('hidden');
    if (S.kind === 'dir' || S.kind === 'file') {
      act.classList.remove('hidden');
      pack.classList.remove('hidden');
      if (!S.outTouched || !$('packOut').value) $('packOut').value = defaultOutput();
      var cnt = S.kind === 'dir' ? S.sel.size : 0;
      $('btnPack').textContent = cnt > 0 ? t('pack') + ' (' + cnt + ')' : t('pack');
    } else if (S.kind === 'archive') {
      act.classList.remove('hidden');
      unpack.classList.remove('hidden');
      var permitted = !!(S.av && S.av.permitted);
      if (!S.unpackInit) { $('unpackDest').value = suggestUnpackName(); S.unpackInit = true; }
      var rows = currentRows();
      var choices = selectedChoices(rows);
      var bs = $('btnUnpackSel');
      if (choices.length > 0 && permitted) {
        bs.classList.remove('hidden'); bs.textContent = t('unpackSel') + ' (' + choices.length + ')';
      } else bs.classList.add('hidden');
      $('btnUnpack').disabled = !permitted;
      bs.disabled = !permitted;
      if (!permitted) { $('lockHint').classList.remove('hidden'); $('lockHint').textContent = t('lockHint'); }
    } else {
      act.classList.add('hidden');
    }
    $('btnUp').disabled = S.kind === '';
  }

  function selectedChoices(rows) {
    var out = [];
    for (var i = 0; i < rows.length; i++) if (S.sel.has(rows[i].key)) out.push({ name: rows[i].name, directory: !!rows[i].dir });
    return out;
  }

  function renderAll() {
    applyI18n();
    $('pathInput').value = S.path || '';
    renderStatus();
    renderCrumbs();
    renderTable();
    renderActions();
  }

  function resetView() {
    S.sel = new Set(); S.prefix = ''; S.outTouched = false; S.fmtTouched = false; S.unpackInit = false;
    $('packOut').value = '';
  }

  function openDir(path) {
    busy(true, t('loading'));
    return api('/api/fs?path=' + encodeURIComponent(path)).then(function (j) {
      S.kind = 'dir'; S.path = j.listing.path; S.listing = j.listing; S.entries = []; S.av = null; S.entriesError = '';
      resetView();
      busy(false); renderAll();
    }).catch(function (e) { busy(false); toast(e.message, 'err'); });
  }
  function applyOpen(j) {
    resetView();
    S.path = j.path;
    if (j.kind === 'dir') { S.kind = 'dir'; S.listing = j.listing; S.entries = []; S.av = null; S.entriesError = ''; }
    else if (j.kind === 'archive') { S.kind = 'archive'; S.entries = j.entries || []; S.av = j.av || null; S.entriesError = j.entries_error || ''; S.listing = null; }
    else { S.kind = 'file'; S.fileInfo = j; S.entries = []; S.av = null; S.listing = null; S.entriesError = ''; }
    renderAll();
  }
  function openPath(path) {
    if (!path || !path.trim()) { toast(t('errEmpty'), 'err'); return; }
    busy(true, t('reading'));
    api('/api/open', { path: path.trim() }).then(function (j) { busy(false); applyOpen(j); })
      .catch(function (e) { busy(false); toast(t('errOpen') + ': ' + e.message, 'err'); });
  }

  function goUp() {
    if (S.kind === 'dir' && S.listing) { if (S.listing.parent) openDir(S.listing.parent); return; }
    if (S.kind === 'archive') {
      if (S.prefix) { var p = S.prefix.replace(/\/$/, ''); var i = p.lastIndexOf('/'); S.prefix = i < 0 ? '' : p.slice(0, i + 1); S.sel = new Set(); renderAll(); }
      else openDir(dirname(S.path));
      return;
    }
    if (S.path) openDir(dirname(S.path));
  }

  function stateLabel(st) { return t(st === 'clear' ? 'clear' : st === 'review' ? 'review' : st === 'blocked' ? 'blocked' : st === 'test' ? 'test' : 'incomplete'); }

  function fileAnalysisNote(a) {
    if (!a || typeof a !== 'object') return '';
    var p = [];
    if (a.entropy_bits != null) p.push('H=' + Number(a.entropy_bits).toFixed(2));
    if (a.packed) p.push('packed');
    if (a.scripts && typeof a.scripts === 'object') {
      var s = 'scripts:' + (a.scripts.language || '?');
      if (a.scripts.encoded_blobs) s += ' enc=' + a.scripts.encoded_blobs;
      if (a.scripts.decoded_stages) s += ' stages=' + a.scripts.decoded_stages;
      p.push(s);
    }
    if (Array.isArray(a.signals) && a.signals.length) p.push('sig=' + a.signals.slice(0, 4).join(','));
    if (a.pe && typeof a.pe === 'object') p.push('pe' + (a.pe.packed ? ' packed' : ''));
    if (a.elf && typeof a.elf === 'object') p.push('elf' + (a.elf.packed ? ' packed' : ''));
    if (a.office && typeof a.office === 'object') {
      var op = [];
      if (a.office.macros) op.push('macros');
      if (a.office.auto_exec) op.push('auto');
      if (a.office.activex) op.push('activex');
      if (a.office.external_targets) op.push('ext');
      if (a.office.embedded_objects) op.push('embed');
      if (op.length) p.push('office:' + op.join('/'));
      else if (a.office.kind) p.push('office:' + a.office.kind);
    }
    if (a.pdf && typeof a.pdf === 'object') {
      var pp = [];
      if (a.pdf.javascript || a.pdf.obfuscated_javascript) pp.push(a.pdf.obfuscated_javascript ? 'obf-js' : 'js');
      if (a.pdf.open_action) pp.push('open');
      if (a.pdf.launch) pp.push('launch');
      if (a.pdf.embedded_files) pp.push('embed');
      if (a.pdf.xfa) pp.push('xfa');
      if (pp.length) p.push('pdf:' + pp.join('/'));
    }
    return p.join(' · ');
  }
  function showReport(extraError) {
    var av = S.av;
    if (!av) return;
    var files = av.files || [];
    var findings = av.findings || [];
    var html = '';
    if (extraError) html += '<div class="warn">' + esc(extraError) + '</div>';
    html += '<div><span class="pill ' + esc(av.state) + '">' + esc(stateLabel(av.state)) + '</span> <b>' + esc(av.verdict || av.label || '') + '</b></div>';
    html += '<div class="rep-grid">' +
      '<div class="rep-stat"><div class="k">' + esc(t('verdict')) + '</div><div class="v">' + esc(av.verdict || '') + '</div></div>' +
      '<div class="rep-stat"><div class="k">' + esc(t('score')) + '</div><div class="v">' + esc(av.score || 0) + '</div></div>' +
      '<div class="rep-stat"><div class="k">' + esc(t('format2')) + '</div><div class="v">' + esc(av.container_format || '') + '</div></div>' +
      '<div class="rep-stat"><div class="k">' + esc(t('archiveSize')) + '</div><div class="v">' + esc(fmtBytes(av.archive_size, true)) + '</div></div>' +
      '<div class="rep-stat"><div class="k">' + esc(t('files')) + '</div><div class="v">' + files.length + '</div></div>' +
      '<div class="rep-stat"><div class="k">' + esc(t('coverage2')) + '</div><div class="v">' + esc(av.coverage_line || (av.coverage ? av.coverage.status : '') || '') + '</div></div>' +
      '</div>';
    html += '<div class="note mono">' + esc(av.archive_sha256 || '') + '</div>';
    var verMeta = [];
    if (av.report_version) verMeta.push('CustomAV report v' + av.report_version);
    if (av.engine_version) verMeta.push(String(av.engine_version));
    if (av.ruleset_version != null && av.ruleset_version !== '') verMeta.push('ruleset ' + av.ruleset_version);
    if (av.stats && typeof av.stats === 'object') {
      if (av.stats.duration_ms != null) verMeta.push(String(av.stats.duration_ms) + ' ms');
      if (av.stats.decoded_stages) verMeta.push('stages ' + av.stats.decoded_stages);
    }
    if (verMeta.length) html += '<div class="note mono" style="margin-top:4px">' + esc(verMeta.join(' · ')) + '</div>';
    html += '<div class="note" style="margin-top:8px">' + esc(t('legend')) + '</div>';
    html += '<div class="rep-sec">' + esc(t('findings')) + ' (' + findings.length + ')</div>';
    if (!findings.length) html += '<div class="note">' + esc(t('noFindings')) + '</div>';
    for (var i = 0; i < Math.min(findings.length, 60); i++) {
      var f = findings[i];
      var fmeta = [];
      if (f.severity) fmeta.push(String(f.severity));
      if (f.confidence) fmeta.push('conf ' + String(f.confidence));
      if (f.stage) fmeta.push(String(f.stage));
      if (Array.isArray(f.tags) && f.tags.length) fmeta.push(f.tags.join(', '));
      html += '<div class="rep-finding"><b>' + esc(f.rule) + '</b> <span class="pill ' + (f.category === 'malware' ? 'blocked' : 'incomplete') + '">' + esc(f.category) + ' · ' + esc(f.points) + '</span><div class="mono" style="margin:3px 0">' + esc(f.path) + '</div><div>' + esc(f.detail) + '</div>' + (fmeta.length ? '<div class="note">' + esc(fmeta.join(' · ')) + '</div>' : '') + '</div>';
    }
    html += '<div class="rep-sec">' + esc(t('filesTable')) + ' (' + files.length + ')</div>';
    html += '<table class="rep-tbl"><thead><tr><th>' + esc(t('fileCol')) + '</th><th>' + esc(t('sizeCol')) + '</th><th>' + esc(t('stateCol')) + '</th><th>' + esc(t('coverCol')) + '</th></tr></thead><tbody>';
    for (var k = 0; k < Math.min(files.length, 300); k++) {
      var fl = files[k];
      var cov = fl.coverage ? (fl.coverage.status + (fl.coverage.skipped_type ? ' (' + fl.coverage.skipped_type + ')' : '')) : '';
      var note = fileAnalysisNote(fl.analysis);
      html += '<tr><td class="mono">' + esc(fl.path) + (note ? '<div class="note" style="margin-top:2px">' + esc(note) + '</div>' : '') + '</td><td>' + esc(fmtBytes(fl.size, true)) + '</td><td><span class="pill ' + esc(fl.state) + '">' + esc(stateLabel(fl.state)) + '</span></td><td>' + esc(cov) + '</td></tr>';
    }
    html += '</tbody></table>';
    if (files.length > 300) html += '<div class="note" style="margin-top:6px">' + esc(t('moreFiles', { n: 300 })) + '</div>';
    if (av.report_truncated) html += '<div class="warn">' + esc(t('truncated')) + '</div>';
    if (av.limitations && av.limitations.length) {
      html += '<div class="rep-sec">' + esc(t('limits')) + '</div><ul style="margin:4px 0 0; padding-left: 20px; color: #4a5a6b; font-size: 13px;">';
      av.limitations.forEach(function (l) { html += '<li>' + esc(l) + '</li>'; });
      html += '</ul>';
    }
    openModal(t('reportTitle'), html, [
      { label: t('downloadJson'), cls: 'ghost', act: function () { downloadReport(); } },
      { label: t('close'), cls: 'primary', act: closeModal }
    ], true);
  }
  function downloadReport() {
    if (!S.av) return;
    var full = {};
    for (var k in S.av) if (k !== 'summary' && k !== 'label' && k !== 'state' && k !== 'permitted' && k !== 'coverage_line') full[k] = S.av[k];
    var blob = new Blob([JSON.stringify(full, null, 2) + '\n'], { type: 'application/json' });
    var a = document.createElement('a');
    a.href = URL.createObjectURL(blob);
    a.download = 'Fawusk-CustomAV-report.json';
    document.body.appendChild(a); a.click(); a.remove();
    setTimeout(function () { URL.revokeObjectURL(a.href); }, 5000);
  }

  /* ---------------- Modal ---------------- */
  var modalActions = {};
  function openModal(title, bodyHTML, actions, wide) {
    $('modalTitle').textContent = title;
    $('modalBody').innerHTML = bodyHTML;
    var card = document.querySelector('.modal-card');
    card.classList.toggle('wide', !!wide);
    var foot = $('modalFoot');
    foot.innerHTML = '';
    modalActions = {};
    (actions || []).forEach(function (a, i) {
      var b = document.createElement('button');
      b.className = 'btn ' + (a.cls || 'ghost');
      b.textContent = a.label;
      if (a.id) b.id = a.id;
      b.addEventListener('click', function () { a.act(); });
      foot.appendChild(b);
    });
    $('modal').classList.remove('hidden');
  }
  function closeModal() { $('modal').classList.add('hidden'); $('modalBody').innerHTML = ''; $('modalFoot').innerHTML = ''; }
  $('modalX').addEventListener('click', closeModal);
  $('modal').addEventListener('mousedown', function (e) { if (e.target === $('modal')) closeModal(); });
  document.addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && !$('modal').classList.contains('hidden')) { e.preventDefault(); closeModal(); }
  });

  /* ---------------- File browser ---------------- */
  function openBrowser(opts) {
    var cur = { path: opts.start || S.home || '/', entries: [], parent: '', sel: null };
    function load(path) {
      return api('/api/fs?path=' + encodeURIComponent(path)).then(function (j) {
        cur.path = j.listing.path; cur.parent = j.listing.parent; cur.entries = j.listing.entries; cur.sel = null;
        draw();
      }).catch(function (e) { toast(e.message, 'err'); });
    }
    function draw() {
      var list = '';
      if (cur.parent) list += '<div class="browser-item" data-nav="' + esc(cur.parent) + '">' + iconHTML('folder') + '<span class="nm">.. ' + esc(t('upFolder')) + '</span></div>';
      cur.entries.forEach(function (e, i) {
        var cls = (cur.sel === e.path) ? ' sel' : '';
        list += '<div class="browser-item' + cls + '" data-i="' + i + '" data-dir="' + (e.dir ? '1' : '0') + '">' + iconHTML(e.kind || (e.dir ? 'folder' : 'file')) +
          '<span class="nm">' + esc(e.name) + '</span><span class="sz">' + (e.dir ? '' : esc(fmtBytes(e.size, e.size_known))) + '</span></div>';
      });
      if (!cur.entries.length) list = '<div class="empty" style="padding:30px">' + esc(t('emptyFolder')) + '</div>';
      var body = '<div class="browser-path"><input id="brPath" class="inp" value="' + esc(cur.path) + '" spellcheck="false" autocomplete="off"><button id="brGo" class="btn ghost">' + esc(t('go')) + '</button></div>' +
        '<div class="browser-list" id="brList">' + list + '</div>';
      if (opts.mode === 'save') {
        body += '<div class="rowline"><label style="font-weight:600;font-size:13px;color:var(--muted)">' + esc(t('fileName')) + '</label><input id="brName" class="inp" spellcheck="false" autocomplete="off" value="' + esc(opts.name || '') + '"></div>';
      }
      var actions = [{ label: t('cancel'), cls: 'ghost', act: closeModal }];
      if (opts.mode === 'dir') {
        actions.push({ label: t('chooseFolder'), cls: 'primary', act: function () { var p = cur.path; closeModal(); opts.onPick(p); } });
      } else if (opts.mode === 'file') {
        actions.push({ label: t('choose'), cls: 'primary', id: 'brChoose', act: function () { if (!cur.sel) { toast(t('errEmpty'), 'err'); return; } var p = cur.sel; closeModal(); opts.onPick(p); } });
      } else {
        actions.push({ label: t('save'), cls: 'primary', act: function () {
          var nm = ($('brName').value || '').trim(); if (!nm) { toast(t('errEmpty'), 'err'); return; }
          var p = /^\//.test(nm) ? nm : joinPath(cur.path, nm); closeModal(); opts.onPick(p);
        } });
      }
      openModal(opts.title, body, actions, false);
      $('brGo').addEventListener('click', function () { load($('brPath').value.trim()); });
      $('brPath').addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); load($('brPath').value.trim()); } });
      $('brList').addEventListener('click', function (e) {
        var nav = e.target.closest('[data-nav]');
        if (nav) { load(nav.getAttribute('data-nav')); return; }
        var it = e.target.closest('.browser-item[data-i]');
        if (!it) return;
        var en = cur.entries[parseInt(it.getAttribute('data-i'), 10)];
        if (!en) return;
        if (en.dir) { load(en.path); return; }
        if (opts.mode === 'file') { cur.sel = en.path; draw(); }
        else if (opts.mode === 'save') { $('brName').value = en.name; }
      });
      $('brList').addEventListener('dblclick', function (e) {
        var it = e.target.closest('.browser-item[data-i]');
        if (!it) return;
        var en = cur.entries[parseInt(it.getAttribute('data-i'), 10)];
        if (en && en.dir) { load(en.path); return; }
        if (en && opts.mode === 'file') { var p = en.path; closeModal(); opts.onPick(p); }
      });
    }
    openModal(opts.title || '', '', [{ label: t('cancel'), cls: 'ghost', act: closeModal }], false);
    load(cur.path);
  }

  /* ---------------- Actions ---------------- */
  function confirmPack() {
    var format = $('format').value, level = parseInt($('level').value, 10);
    var output = $('packOut').value.trim();
    if (!output) { toast(t('errEmpty'), 'err'); return; }
    var cnt = S.kind === 'dir' ? S.sel.size : 0;
    var src = cnt > 0 ? t('sourceSel', { n: cnt }) : (t('sourceCur') + ': ' + S.path);
    var lvlLabel = { 1: t('lvlFast'), 6: t('lvlGood'), 9: t('lvlMax') }[level];
    var body = '<div class="note">' + esc(src) + '</div>' +
      '<div class="rep-grid">' +
      '<div class="rep-stat"><div class="k">' + esc(t('formatW')) + '</div><div class="v">' + esc(format.toUpperCase()) + '</div></div>' +
      '<div class="rep-stat"><div class="k">' + esc(t('levelW')) + '</div><div class="v">' + esc(lvlLabel) + '</div></div>' +
      '<div class="rep-stat" style="grid-column: span 2"><div class="k">' + esc(t('outputW')) + '</div><div class="v mono">' + esc(output) + '</div></div></div>' +
      '<div class="rowline"><label class="chk"><input type="checkbox" id="pkSkip"> <span>' + esc(t('skipScan')) + '</span></label></div>' +
      '<div class="note" id="pkWarn">' + esc(t('skipWarn')) + '</div>' +
      '<div class="warn hidden" id="pkRisk">' + esc(t('skipWarn2')) + '</div>';
    openModal(t('packConfirmTitle'), body, [
      { label: t('cancel'), cls: 'ghost', act: closeModal },
      { label: t('packGo'), cls: 'primary', id: 'pkGo', act: function () { runPack($('pkSkip').checked, format, level, output); } }
    ], false);
    $('pkSkip').addEventListener('change', function () {
      var on = this.checked;
      $('pkRisk').classList.toggle('hidden', !on);
      $('pkGo').textContent = on ? t('packRisk') : t('packGo');
      $('pkGo').className = 'btn ' + (on ? 'danger' : 'primary');
    });
  }
  function runPack(skip, format, level, output) {
    closeModal();
    var inputs = (S.kind === 'dir' && S.sel.size > 0) ? Array.from(S.sel) : [S.path];
    busy(true, t('packing'));
    api('/api/pack', { paths: inputs, format: format, level: level, output: output, skip_scan: skip }).then(function (j) {
      busy(false);
      if (j.ok) {
        toast(t('packed') + ': ' + j.output, 'ok');
        if (S.kind === 'dir') { openDir(S.path); return; }
        S.outTouched = false; renderAll();
        return;
      }
      toast(j.error || t('errOpen'), 'err');
      if (j.av) { S.av = j.av; showReport(j.error); }
    }).catch(function (e) { busy(false); toast(e.message, 'err'); });
  }
  function doUnpack(selected) {
    var dest = $('unpackDest').value.trim();
    if (!dest) { toast(t('errEmpty'), 'err'); return; }
    busy(true, t('unpacking'));
    var body = { path: S.path, dest: dest };
    if (selected && selected.length) body.selected = selected;
    api('/api/unpack', body).then(function (j) {
      busy(false);
      if (j.av) S.av = j.av;
      if (j.ok) { toast(t('unpackedOk') + ': ' + j.dest, 'ok'); }
      else { toast(j.error || t('errOpen'), 'err'); }
      renderAll();
      if (!j.ok && j.av) showReport(j.error);
    }).catch(function (e) { busy(false); toast(e.message, 'err'); });
  }
  function doPreview(name) {
    busy(true, t('previewing'));
    fetch('/api/preview', { method: 'POST', headers: { 'X-Fawusk-Token': TOKEN, 'Content-Type': 'application/json' }, body: JSON.stringify({ path: S.path, name: name }) })
      .then(function (r) {
        if (!r.ok) { return r.json().catch(function () { return { error: r.statusText }; }).then(function (j) { throw new Error(j.error || r.statusText); }); }
        return r.blob();
      }).then(function (blob) {
        busy(false);
        var base = basename(name).replace(/[\\/:*?"<>|]/g, '_');
        var ext = extOf(name);
        var url = URL.createObjectURL(blob);
        var a = document.createElement('a');
        a.href = url;
        if (ext === '.docx' || ext === '.xlsx' || ext === '.pptx') { a.download = base; } else { a.target = '_blank'; a.rel = 'noopener'; }
        document.body.appendChild(a); a.click(); a.remove();
        setTimeout(function () { URL.revokeObjectURL(url); }, 60000);
        toast(t('previewOpened'), 'ok');
      }).catch(function (e) { busy(false); toast(e.message, 'err'); });
  }

  /* ---------------- Settings / quit ---------------- */
  function showSettings() {
    var s = S.settings || {};
    var body = '<div style="display:flex;gap:8px;margin-bottom:12px">' +
      '<button type="button" class="btn" id="tabGen">' + esc(t('settingsTabGeneral')) + '</button>' +
      '<button type="button" class="btn ghost" id="tabUpd">' + esc(t('settingsTabUpdates')) + '</button></div>' +
      '<div id="paneGen">' +
      '<div class="rowline"><label style="width:170px;color:var(--muted)">' + esc(t('language')) + '</label><select id="stLang" class="sel" style="max-width:220px"><option value="RU">Русский</option><option value="EN">English</option></select></div>' +
      '<div class="rowline"><label style="width:170px;color:var(--muted)">' + esc(t('cpu')) + '</label><select id="stCpu" class="sel" style="max-width:220px">' +
      '<option value="0">' + esc(t('auto')) + '</option><option value="1">1</option><option value="2">2</option><option value="4">4</option></select></div>' +
      '<div class="rowline"><label style="width:170px;color:var(--muted)">' + esc(t('mem')) + '</label><select id="stMem" class="sel" style="max-width:220px">' +
      '<option value="256">256 MiB</option><option value="512">512 MiB</option><option value="1024">1024 MiB</option><option value="2048">2048 MiB</option></select></div>' +
      '<div class="note">' + esc(t('noteRes')) + '</div></div>' +
      '<div id="paneUpd" style="display:none"><p>' + esc(t('updCurrent')) + '<b>' + esc(S.version || '') + '</b></p>' +
      '<p class="note">' + esc(t('updNote')) + '</p>' +
      '<button type="button" class="btn" id="updCheckBtn">' + esc(t('updCheckBtn')) + '</button> ' +
      '<span id="updStatus" class="note"></span></div>';
    openModal(t('settingsTitle'), body, [
      { label: t('cancel'), cls: 'ghost', act: closeModal },
      { label: t('saveS'), cls: 'primary', act: function () {
        api('/api/settings', { language: $('stLang').value, cpu: parseInt($('stCpu').value, 10), memory_mib: parseInt($('stMem').value, 10) }).then(function (j) {
          S.settings = j.settings; S.lang = j.settings.language; closeModal(); toast(t('saved'), 'ok'); renderAll();
        }).catch(function (e) { toast(e.message, 'err'); });
      } }
    ], false);
    $('stLang').value = s.language || S.lang;
    $('stCpu').value = String(s.cpu || 0);
    $('stMem').value = String(s.memory_mib || 512);
    function selectTab(upd) {
      $('paneGen').style.display = upd ? 'none' : '';
      $('paneUpd').style.display = upd ? '' : 'none';
      $('tabGen').className = upd ? 'btn ghost' : 'btn';
      $('tabUpd').className = upd ? 'btn' : 'btn ghost';
    }
    $('tabGen').onclick = function () { selectTab(false); };
    $('tabUpd').onclick = function () { selectTab(true); };
    $('updCheckBtn').onclick = function () {
      $('updStatus').textContent = t('updChecking');
      api('/api/update-check', {}).then(function (j) {
        if (j.error) { $('updStatus').textContent = t('updFailed') + j.error; return; }
        if (!j.available) { $('updStatus').textContent = t('updLatest') + (j.current || S.version || ''); return; }
        $('updStatus').textContent = t('updAvailable') + (j.label || '');
        if (j.url) { var a = document.createElement('a'); a.href = j.url; a.target = '_blank'; a.rel = 'noopener'; a.textContent = t('updUpdate'); a.style.marginLeft = '10px'; $('updStatus').appendChild(a); }
      }).catch(function (e) { $('updStatus').textContent = t('updFailed') + e.message; });
    };
  }
  function showUpdatePrompt(label, url) {
    openModal(t('updTitle'), '<p>' + esc(t('updPrompt').replace('{v}', label || '')) + '</p>', [
      { label: t('updLater'), cls: 'ghost', act: function () { api('/api/update-snooze', { version: label || '' }).catch(function () {}); closeModal(); } },
      { label: t('updUpdate'), cls: 'primary', act: function () { closeModal(); if (url) window.open(url, '_blank', 'noopener'); } }
    ], false);
  }
  function quitApp() {
    openModal(t('quitTitle'), '<p>' + esc(t('quitText')) + '</p>', [
      { label: t('cancel'), cls: 'ghost', act: closeModal },
      { label: t('quitYes'), cls: 'danger', act: function () {
        api('/api/quit', {}).then(function () {
          closeModal();
          document.body.innerHTML = '<div style="display:flex;align-items:center;justify-content:center;height:100vh;font:600 18px Segoe UI,system-ui,sans-serif;color:#42576d">' + esc(t('stopped')) + '</div>';
        }).catch(function () { closeModal(); });
      } }
    ], false);
  }

  /* ---------------- Events ---------------- */
  $('btnOpen').addEventListener('click', function () {
    var start = S.path ? (S.kind === 'dir' ? S.path : dirname(S.path)) : '';
    openBrowser({ mode: 'file', title: t('browserOpen'), start: start, onPick: function (p) { openPath(p); } });
  });
  $('btnGo').addEventListener('click', function () { openPath($('pathInput').value); });
  $('pathInput').addEventListener('keydown', function (e) { if (e.key === 'Enter') { e.preventDefault(); openPath(this.value); } });
  $('btnUp').addEventListener('click', goUp);
  $('btnReport').addEventListener('click', function () { showReport(); });
  $('btnSettings').addEventListener('click', showSettings);
  $('btnQuit').addEventListener('click', quitApp);
  $('lang').addEventListener('change', function () {
    var lang = this.value;
    api('/api/settings', { language: lang, cpu: S.settings.cpu || 0, memory_mib: S.settings.memory_mib || 512 }).then(function (j) {
      S.settings = j.settings; S.lang = lang; renderAll();
    }).catch(function (e) { toast(e.message, 'err'); });
  });
  document.querySelectorAll('.tbl thead th').forEach(function (th) {
    th.addEventListener('click', function () {
      var col = th.getAttribute('data-sort');
      if (S.sort.col === col) S.sort.desc = !S.sort.desc; else { S.sort.col = col; S.sort.desc = false; }
      renderTable();
      // refresh selection count/meta after sort
      renderActions();
    });
  });
  $('crumbs').addEventListener('click', function (e) {
    var b = e.target.closest('[data-dir]');
    if (b) { openDir(b.getAttribute('data-dir')); return; }
    var p = e.target.closest('[data-prefix]');
    if (p) { S.prefix = p.getAttribute('data-prefix'); S.sel = new Set(); renderAll(); }
  });
  $('rows').addEventListener('click', function (e) {
    var tr = e.target.closest('tr[data-key]');
    if (!tr) return;
    var key = tr.getAttribute('data-key');
    if (e.ctrlKey || e.metaKey) { if (S.sel.has(key)) S.sel.delete(key); else S.sel.add(key); }
    else { S.sel = new Set([key]); }
    renderTable(); renderActions();
  });
  $('rows').addEventListener('dblclick', function (e) {
    var tr = e.target.closest('tr[data-key]');
    if (!tr) return;
    var key = tr.getAttribute('data-key');
    var rows = currentRows();
    var row = null;
    for (var i = 0; i < rows.length; i++) if (rows[i].key === key) { row = rows[i]; break; }
    if (!row) return;
    if (row.dir) {
      if (S.kind === 'dir') openDir(row.path);
      else if (S.kind === 'archive') { S.prefix = row.name.replace(/\/?$/, '/'); S.sel = new Set(); renderAll(); }
      return;
    }
    if (S.kind === 'archive') doPreview(row.name);
  });
  $('format').addEventListener('change', function () {
    if (!S.outTouched) $('packOut').value = defaultOutput();
  });
  $('packOut').addEventListener('input', function () { S.outTouched = true; });
  $('packOutBrowse').addEventListener('click', function () {
    var cur = $('packOut').value.trim();
    var dir = cur ? dirname(cur) : (S.kind === 'dir' ? dirname(S.path) : dirname(S.path));
    openBrowser({ mode: 'save', title: t('browserSave') + ' — ' + basename(cur || defaultOutput()), start: dir, name: basename(cur || defaultOutput()), onPick: function (p) { $('packOut').value = p; S.outTouched = true; } });
  });
  $('btnPack').addEventListener('click', confirmPack);
  $('unpackDest').addEventListener('input', function () { S.unpackInit = true; });
  $('unpackBrowse').addEventListener('click', function () {
    var cur = $('unpackDest').value.trim();
    openBrowser({ mode: 'dir', title: t('browserUnpack'), start: cur ? dirname(cur) : dirname(S.path), onPick: function (parent) {
      var want = basename(cur || suggestUnpackName());
      $('unpackDest').value = joinPath(parent, want); S.unpackInit = true;
    } });
  });
  $('btnUnpack').addEventListener('click', function () { doUnpack(null); });
  $('btnUnpackSel').addEventListener('click', function () {
    var ch = selectedChoices(currentRows());
    if (!ch.length) { toast(t('noSel'), 'err'); return; }
    doUnpack(ch);
  });

  /* ---------------- Init ---------------- */
  api('/api/state').then(function (j) {
    S.version = j.version || ''; S.lang = j.language || 'RU'; S.settings = j.settings || {}; S.home = j.home || '/';
    renderAll();
    if (START_PATH) { var sp = START_PATH; START_PATH = ''; openPath(sp); }
    api('/api/update-check?startup=1', {}).then(function (j) { if (j && j.prompt && j.available) showUpdatePrompt(j.label, j.url); }).catch(function () {});
  }).catch(function (e) {
    document.body.innerHTML = '<div style="padding:40px;font:16px Segoe UI,system-ui,sans-serif;color:#9d2a22">Fawusk: ' + esc(e.message) + '</div>';
  });
})();
