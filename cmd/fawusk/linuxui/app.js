/* Fawusk — local web UI for the Linux build (vanilla JS, no external assets). */
(function () {
  'use strict';

  var initialQuery = new URLSearchParams(location.search);
  var initialHash = new URLSearchParams(location.hash.replace(/^#/, ''));
  var TOKEN = initialHash.get('t') || initialQuery.get('t') || '';
  var START_PATH = initialQuery.get('p') || initialHash.get('p') || '';
  if (TOKEN && window.history && history.replaceState) {
    try {
      initialQuery.delete('t');
      var cleanQuery = initialQuery.toString();
      history.replaceState(null, '', location.pathname + (cleanQuery ? '?' + cleanQuery : ''));
    } catch (e) {}
  }
  try {
    if (TOKEN) sessionStorage.setItem('fawusk_token', TOKEN);
    else TOKEN = sessionStorage.getItem('fawusk_token') || '';
  } catch (e) {}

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
    updPromptNote: 'Откроется страница релиза на GitHub в браузере. Текущая версия останется установленной.',
    updPromptNoteInstall: 'Установщик будет скачан, проверен по SHA-256 и установлен автоматически. Fawusk закроется и откроется снова.',
    updCheckSub: 'Запрос к GitHub Releases…',
    updDownloadInstall: 'Скачать и установить',
    updOpenRelease: 'Открыть страницу релиза',
    updPhaseChecking: 'Проверка обновления…',
    updPhaseDownloading: 'Скачивание обновления… {p}% ({done} / {total})',
    updPhaseInstalling: 'Запуск установщика и закрытие Fawusk…',
    updPhaseClosing: 'Fawusk закрывается…',
    updFlowReady: 'Обновление {v} скачано и проверено. Fawusk закроется, установит новую версию и откроется снова.',
    updFlowError: 'Не удалось обновить Fawusk',
    updFlowErrorUnknown: 'Неизвестная ошибка',
    updFlowLatest: 'У вас уже установлена последняя версия Fawusk.',
    updFlowVersion: 'Версия: {v}',
    updInstallClose: 'Установить и закрыть',
    languageTitle: 'Язык интерфейса',
    pathLabel: 'Путь к файлу, папке или архиву',
    pathAria: 'Текущий путь',
    filesAria: 'Содержимое папки или архива',
    dismiss: 'Скрыть сообщение',
    fatalTitle: 'Не удалось подключиться к локальному серверу Fawusk',
    rowsOne: 'элемент', rowsFew: 'элемента', rowsMany: 'элементов',
    selCount: 'выбрано: {n}',
      unlockHint: 'Архив зашифрован: введите пароль, чтобы прочитать список файлов и распаковать его.',
      keysTitle: 'Горячие клавиши',
      settings: 'Настройки', quit: 'Выход', open: 'Открыть…', go: 'Перейти', up: 'Вверх',
      report: 'Отчёт…', format: 'Формат архива', level: 'Сжатие', output: 'Сохранить архив как',
      browse: 'Обзор…', pack: 'Упаковать', dest: 'Куда распаковать (новая папка)', unpackAll: 'Распаковать всё…',
      unpackSel: 'Распаковать выбранное', colName: 'Имя', colSize: 'Размер', colDate: 'Дата изменения',
      fmtFaw3: 'FAW 3 · рекомендуемый', fmtFaw2: 'FAW 2 · классический', fmtFaw1: 'FAW 1 · совместимость', fmtZip: 'ZIP · совместимый',
      lvlFast: 'Быстрый', lvlGood: 'Хороший', lvlMax: 'Максимальный',
      welcomeTitle: 'Откройте файл или папку', welcomeHint: 'Локальный интерфейс Fawusk работает только на этом компьютере (127.0.0.1).',
      plainFile: 'Обычный файл', plainFileHint: 'Ниже можно упаковать этот файл в архив.',
      emptyDir: 'Папка пуста', emptyArchiveDir: 'В этой папке архива нет файлов', notScanned: 'Архив не прочитан',
      reading: 'Чтение и проверка…', avIntro: 'CustomAV · проверка при открытии и создании архива', avIntroSub: 'Статический анализ без запуска файлов. Угрозы ищутся по понятным правилам, а не «на глаз».',
      rows: 'элементов', sel: 'выбрано', footL: 'Windows-версия ставится установщиком; на Linux это локальный веб-интерфейс в браузере.', footR: 'Проверяйте важные архивы на копиях',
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
      settingsTitle: 'Настройки', language: 'Язык', cpu: 'Лимит потоков CPU', mem: 'Бюджет памяти', auto: 'Авто (все ядра)', saveS: 'Сохранить', saved: 'Настройки сохранены',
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
    updPromptNote: 'The GitHub release page will open in your browser. Your current version will stay installed.',
    updPromptNoteInstall: 'The installer will be downloaded, verified with SHA-256 and installed automatically. Fawusk will close and reopen.',
    updCheckSub: 'Contacting GitHub Releases…',
    updDownloadInstall: 'Download and install',
    updOpenRelease: 'Open release page',
    updPhaseChecking: 'Checking for updates…',
    updPhaseDownloading: 'Downloading update… {p}% ({done} / {total})',
    updPhaseInstalling: 'Starting the installer and closing Fawusk…',
    updPhaseClosing: 'Fawusk is closing…',
    updFlowReady: 'Update {v} has been downloaded and verified. Fawusk will close, install the new version and start again.',
    updFlowError: 'Could not update Fawusk',
    updFlowErrorUnknown: 'Unknown error',
    updFlowLatest: 'You already have the latest version of Fawusk installed.',
    updFlowVersion: 'Version: {v}',
    updInstallClose: 'Install and close',
    languageTitle: 'Interface language',
    pathLabel: 'Path to a file, folder or archive',
    pathAria: 'Current path',
    filesAria: 'Folder or archive contents',
    dismiss: 'Dismiss message',
    fatalTitle: 'Could not connect to the local Fawusk server',
    rowsOne: 'item', rowsFew: 'items', rowsMany: 'items',
    selCount: '{n} selected',
      unlockHint: 'The archive is encrypted: enter the password to read the file list and extract it.',
      keysTitle: 'Keyboard shortcuts',
      settings: 'Settings', quit: 'Quit', open: 'Open…', go: 'Go', up: 'Up',
      report: 'Report…', format: 'Archive format', level: 'Compression', output: 'Save archive as',
      browse: 'Browse…', pack: 'Pack', dest: 'Extract to (new folder)', unpackAll: 'Extract all…',
      unpackSel: 'Extract selected', colName: 'Name', colSize: 'Size', colDate: 'Modified',
      fmtFaw3: 'FAW 3 · recommended', fmtFaw2: 'FAW 2 · classic', fmtFaw1: 'FAW 1 · compatible', fmtZip: 'ZIP · compatible',
      lvlFast: 'Fast', lvlGood: 'Good', lvlMax: 'Maximum',
      welcomeTitle: 'Open a file or folder', welcomeHint: 'The local Fawusk interface works on this computer only (127.0.0.1).',
      plainFile: 'Plain file', plainFileHint: 'You can pack this file into an archive below.',
      emptyDir: 'Folder is empty', emptyArchiveDir: 'No files in this archive folder', notScanned: 'Archive not read',
      reading: 'Reading and scanning…', avIntro: 'CustomAV · scanning on archive open and creation', avIntroSub: 'Static analysis without running files. Threats are matched by explainable rules, not guessed.',
      rows: 'items', sel: 'selected', footL: 'The Windows build has an installer; on Linux this is a local web interface in your browser.', footR: 'Test important archives on copies',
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
      settingsTitle: 'Settings', language: 'Language', cpu: 'CPU thread limit', mem: 'Memory budget', auto: 'Auto (all cores)', saveS: 'Save', saved: 'Settings saved',
      noteRes: 'Soft Go memory budget and codec worker count; not a hard limit of the whole process memory. CustomAV safety cannot be disabled.',
      pathPh: 'Path to a file, folder or archive', outPh: 'Path of the new archive', destPh: 'Path of the new folder', fnamePh: 'Archive name',
      quitTitle: 'Close Fawusk?', quitText: 'The local web interface will stop. You can close this tab.', quitYes: 'Stop', stopped: 'Fawusk stopped. You can close this tab.',
      errOpen: 'Cannot open', errEmpty: 'Enter a path', fmtZipExt: '.zip', fmtFawExt: '.faw',
      kb: 'KB', mb: 'MB', gb: 'GB', tiny: '<0.01 KB', dash: '—',
      unpackTitle: 'Extraction', confirm: 'Confirm', noSel: 'Select files or folders to extract', done: 'Done',
      entriesErr: 'Archive catalogue read error: '
    }
  };

  /* New RU strings (kept symmetric with the EN block below). Passwords are never stored. */
  Object.assign(I18N.ru, {
    fmtFaw5: 'FAW 5 · дедупликация (блоки)', faw5BoxTitle: 'FAW 5 · дедупликация, шифрование, восстановление и тома', chipDedup: 'блоки переменного размера',
    fmtFaw4: 'FAW 4 · авто (лучший из Zstd/LZMA2)', fmtFaw4Zstd: 'FAW 4 · Zstd (быстро)', fmtFaw4Lzma: 'FAW 4 · LZMA2 (максимум)',
    password: 'Пароль', passSetPh: 'пусто — без шифрования', passOptPh: 'если архив зашифрован',
    recovery: 'Восстановление', recOff: 'без RR', volume: 'Том, МБ',
    passNeeded: 'Архив зашифрован: введите пароль', wrongPass: 'Неверный пароль или архив повреждён',
    f4Enc: 'шифрование AES-256-GCM', f4Rec: 'восстановление', f4Vol: 'том',
    openTitle: 'Открыть файл, папку или архив (Ctrl+O)',
    packTitle: 'Упаковать (Ctrl+P)',
    refresh: 'Обновить',
    refreshTitle: 'Обновить текущий вид (F5)',
    copyPathTitle: 'Копировать текущий путь',
    copiedPath: 'Путь скопирован',
    copyFail: 'Не удалось скопировать путь',
    filterPh: 'Поиск по имени…',
    filterAria: 'Фильтр списка по имени',
    filterClear: 'Очистить поиск',
    noMatchTitle: 'Ничего не найдено',
    noMatchHint: 'Измените запрос или очистите поиск (Esc).',
    shownOf: 'показано {n} из {m}',
    moreRows: 'Показать ещё ({n})',
    packPanelTitle: 'Упаковка архива',
    unpackPanelTitle: 'Распаковка архива',
    packSrcCur: 'Источник: {p}',
    packSrcSel: 'Источник: выбранные элементы ({n})',
    packScanHint: 'CustomAV проверяет содержимое до сохранения; пропуск проверки можно выбрать только в окне подтверждения.',
    unpackHint: 'CustomAV проверяет архив до записи файлов; существующая папка не перезаписывается.',
    faw4BoxTitle: 'FAW 4 · шифрование, восстановление и тома',
    faw4OnlyNote: 'Пароль, восстановление и тома доступны в форматах FAW 4 и FAW 5.',
    passNote: 'Пароль не сохраняется в браузере и в настройках; после успешной упаковки поле очищается.',
    passNoteShort: 'Пароль не сохраняется в браузере и используется только для этой операции.',
    showPass: 'Показать пароль',
    hidePass: 'Скрыть пароль',
    clearField: 'Очистить поле',
    pwWeak: 'Слабый', pwFair: 'Средний', pwGood: 'Хороший', pwStrong: 'Надёжный',
    pwHintShort: 'короче 8 символов — легко подобрать',
    pwTip: '12+ символов, разные регистры, цифры и знаки',
    chipAuto: 'Кодек: авто', chipZstd: 'Кодек: Zstd', chipLzma: 'Кодек: LZMA2',
    chipEnc: 'AES-256-GCM', chipNoEnc: 'без пароля',
    chipRec: 'восстановление {n}%', chipNoRec: 'без восстановления',
    chipVol: 'тома по {n} МБ', chipNoVol: 'один файл',
    chipCodecVal: 'кодек: {c}',
    archEntries: 'файлов: {n}', archSize: 'архив: {s}', archEncrypted: 'зашифрован', chipLocked: 'нужен пароль',
    outExtHint: 'Расширение не совпадает с форматом: нужно {ext}',
    extNeedFaw: 'Имя архива должно заканчиваться на .faw',
    extNeedZip: 'Для ZIP имя архива должно заканчиваться на .zip',
    badVolume: 'Размер тома должен быть целым числом от 0 до 1048576 МБ',
    passTooLong: 'Пароль длиннее 1024 символов',
    elapsedOnly: 'Подготовка операции или этап без известного объёма.',
    progressStalled: 'Нет новых данных о ходе операции. Операция ещё выполняется.',
    progressWait: 'Получение данных о ходе операции…',
    cancelOp: 'Отменить операцию',
    cancelling: 'Отмена…',
    cancelled: 'Операция отменена',
    unpackedOkStats: 'Распаковано в новую папку: {dest} · {size} за {t} · в среднем {speed}',
    packedStats: 'Архив создан: {out} · {t}',
    perSec: '/с',
    metricElapsed: 'Прошло', metricSpeed: 'Скорость', metricEta: 'Осталось', metricProcessed: 'Обработано',
    activityTitle: 'История операций', activitySub: 'Текущая сессия браузера', activityClear: 'Очистить',
    activityEmpty: 'Завершённые операции появятся здесь.', activityPrivacy: 'Пароли, токены и полные пути не сохраняются.',
    activityCount: '{n} операций', activityDone: 'Готово', activityFailed: 'Ошибка', activityCancelled: 'Отменено',
    activityPack: 'Упаковка', activityUnpack: 'Распаковка', activityOpen: 'Проверка архива', activityPreview: 'Предпросмотр', activityBrowse: 'Чтение папки',
    activityProcessed: '{done} из {total}', activityAverage: 'в среднем {speed}', activityNow: 'Выполняется',
    lockHintPass: 'Архив закрыт паролем: нажмите «Ввести пароль», чтобы прочитать список файлов и распаковать архив.',
    unlock: 'Ввести пароль',
    passTitle: 'Пароль архива',
    passModalHint: 'Архив {name} зашифрован. Введите пароль, чтобы открыть список файлов. Пароль не сохраняется.',
    passModalHintUnpack: 'Архив {name} зашифрован. Введите пароль, чтобы распаковать его. Пароль не сохраняется.',
    continueBtn: 'Продолжить',
    checking: 'Проверка…',
    unlocked: 'Архив разблокирован',
    netErr: 'Нет связи с локальным сервером Fawusk. Проверьте, что процесс ещё запущен.',
    badResp: 'Сервер вернул некорректный ответ',
    forbidden: 'Доступ запрещён: токен сессии устарел. Откройте ссылку из терминала заново.',
    shortcuts: 'Горячие клавиши',
    kOpen: 'Открыть файл или архив',
    kPack: 'Упаковать текущую папку или выбранное',
    kSearch: 'Перейти к поиску по списку',
    kPath: 'Перейти к полю пути',
    kUp: 'На уровень вверх',
    kBackspace: 'На уровень вверх из списка',
    kEnter: 'Открыть папку или показать файл',
    kArrows: 'Перемещение по строкам',
    kCtrlA: 'Выделить все строки',
    kEsc: 'Закрыть окно · снять выделение · очистить поиск',
    kF5: 'Обновить текущий вид',
    kNote: 'Работают, когда курсор не в поле ввода (кроме Ctrl-сочетаний и F5).',
    saving: 'Сохранение…',
    stopping: 'Остановка…',
    brFilterPh: 'Фильтр по имени в папке…',
    brNoMatch: 'В этой папке нет совпадений',
    brFallback: 'Не удалось открыть папку ({e}). Открываю {path}.',
    mgrBtn: 'Архивы',
    mgrTitle: 'Менеджер архивов',
    mgrCountAria: 'Менеджер архивов, в списке: {n}',
    mgrMenuAria: 'Действия с архивом',
    mgrListAria: 'Сохранённые архивы',
    mgrPrivacyNote: 'Пароли хранятся только в памяти этой вкладки и нигде не сохраняются. В списке сохраняются лишь название, путь и время.',
    mgrPwLabel: 'Пароль',
    mgrPwNote: 'не сохраняется',
    mgrPassPh: 'пароль (не сохраняется)',
    mgrPwSet: 'пароль задан',
    mgrPwNone: 'пароль не задан',
    mgrActionsFor: 'Действия: {name}',
    mgrAddCurrent: 'Добавить текущий архив',
    mgrAddTip: 'Добавить открытый сейчас архив в список',
    mgrAddDisabled: 'Сначала откройте архив — тогда его можно будет добавить в список',
    mgrSavedCount: 'В списке: {n}',
    mgrEmptyTitle: 'Пока нет архивов',
    mgrEmptyHint: 'Откройте архив в Fawusk или нажмите «Добавить текущий архив» — он появится здесь. Пароль можно ввести прямо в списке: он останется только в памяти вкладки.',
    mgrOpenedAt: 'открыт {d}',
    mgrAddedAt: 'добавлен {d}',
    mgrMenuOpen: 'Открыть архив',
    mgrMenuUnpack: 'Распаковать…',
    mgrMenuCopy: 'Копировать путь',
    mgrMenuRename: 'Переименовать',
    mgrMenuPass: 'Задать пароль',
    mgrMenuRemove: 'Убрать из списка',
    mgrAddedOk: 'Архив добавлен в список',
    mgrUpdated: 'Запись об архиве обновлена',
    mgrRemoved: 'Архив убран из списка (файл не удалён)',
    mgrRenamed: 'Название сохранено',
    mgrTitleEmpty: 'Введите название',
    mgrRenameTitle: 'Название архива',
    mgrRenameLabel: 'Отображаемое название',
    mgrRenameHint: 'Название нужно только для списка: файл на диске не переименовывается. Путь: {path}',
    mgrUnpackReady: 'Архив открыт: проверьте папку назначения и нажмите «Распаковать всё».',
    mgrUnpackBlocked: 'Распаковка недоступна: архив заблокирован или не прошёл проверку CustomAV.',
    mgrMaxReached: 'Достигнут предел списка архивов ({n})',
    editArchive: 'Редактировать',
    editArchiveTitle: 'Редактировать архив FAW 5',
    updEditorLead: 'Изменения применяются без перепаковки неизменённых файлов. Архив: {name}',
    updArchiveContents: 'Содержимое архива',
    updSelectHint: 'Выберите файл или папку в списке, затем удалите, переименуйте или замените.',
    updNoEntries: 'В архиве нет файлов',
    updDelete: 'Удалить выбранное',
    updNewPath: 'Новый путь в архиве',
    updRenameBtn: 'Переименовать',
    updReplaceSource: 'Файл на диске для замены',
    updReplaceBtn: 'Заменить выбранный файл',
    updAddTitle: 'Добавить файл или папку',
    updSourceDisk: 'Источник на диске',
    updArchivePath: 'Путь в архиве (необязательно)',
    updAddBtn: 'Добавить в список',
    updPlanned: 'Запланированные изменения',
    updPlannedEmpty: 'Изменений пока нет.',
    updApply: 'Применить',
    updApplyN: 'Применить ({n})',
    updKindAdd: 'Добавить',
    updKindReplace: 'Заменить',
    updKindDelete: 'Удалить',
    updKindRename: 'Переименовать',
    updNoSelection: 'Выберите элемент в списке архива',
    updNeedSource: 'Укажите файл или папку на диске',
    updNeedNewName: 'Укажите новый путь в архиве',
    updSameName: 'Новый путь совпадает с текущим',
    updReplaceDir: 'Нельзя заменить папку файлом',
    updCodec: 'Кодек новых данных',
    updCodecKeep: 'Не менять',
    updLevel: 'Сжатие новых данных',
    updLevelKeep: 'Не менять',
    updPasswordNote: 'Пароль не сохраняется и используется только для этой операции.',
    updEmpty: 'Добавьте хотя бы одно изменение',
    updRunning: 'Обновление FAW 5…',
    updDone: 'Архив обновлён',
    updDoneStats: 'Архив обновлён: блоков reused {reused}, новых {created}, удалено {removed}',
    updFailed: 'Не удалось обновить архив',
    updDrop: 'Убрать изменение',
    activityUpdate: 'Редактирование архива'
  });

  Object.assign(I18N.en, {
    fmtFaw5: 'FAW 5 · deduplication (chunked)', faw5BoxTitle: 'FAW 5 · deduplication, encryption, recovery and volumes', chipDedup: 'content-defined chunks',
    fmtFaw4: 'FAW 4 · auto (best of Zstd/LZMA2)', fmtFaw4Zstd: 'FAW 4 · Zstd (fast)', fmtFaw4Lzma: 'FAW 4 · LZMA2 (maximum)',
    password: 'Password', passSetPh: 'empty — no encryption', passOptPh: 'if the archive is encrypted',
    recovery: 'Recovery', recOff: 'no RR', volume: 'Volume, MB',
    passNeeded: 'Archive is encrypted: enter password', wrongPass: 'Wrong password or corrupted archive',
    f4Enc: 'AES-256-GCM encryption', f4Rec: 'recovery', f4Vol: 'volume',
    openTitle: 'Open a file, folder or archive (Ctrl+O)',
    packTitle: 'Pack (Ctrl+P)',
    refresh: 'Refresh',
    refreshTitle: 'Refresh the current view (F5)',
    copyPathTitle: 'Copy the current path',
    copiedPath: 'Path copied',
    copyFail: 'Could not copy the path',
    filterPh: 'Search by name…',
    filterAria: 'Filter the list by name',
    filterClear: 'Clear search',
    noMatchTitle: 'No matches',
    noMatchHint: 'Change the query or clear the search (Esc).',
    shownOf: 'showing {n} of {m}',
    moreRows: 'Show more ({n})',
    packPanelTitle: 'Create an archive',
    unpackPanelTitle: 'Extract the archive',
    packSrcCur: 'Source: {p}',
    packSrcSel: 'Source: selected items ({n})',
    packScanHint: 'CustomAV scans the content before saving; skipping the scan is only possible in the confirmation dialog.',
    unpackHint: 'CustomAV checks the archive before writing files; an existing folder is never overwritten.',
    faw4BoxTitle: 'FAW 4 · encryption, recovery and volumes',
    faw4OnlyNote: 'Password, recovery and volumes are available in FAW 4 and FAW 5.',
    passNote: 'The password is not stored in the browser or in settings; the field is cleared after a successful pack.',
    passNoteShort: 'The password is not stored in the browser and is used for this operation only.',
    showPass: 'Show password',
    hidePass: 'Hide password',
    clearField: 'Clear the field',
    pwWeak: 'Weak', pwFair: 'Fair', pwGood: 'Good', pwStrong: 'Strong',
    pwHintShort: 'shorter than 8 characters is easy to guess',
    pwTip: '12+ characters with mixed case, digits and symbols',
    chipAuto: 'Codec: auto', chipZstd: 'Codec: Zstd', chipLzma: 'Codec: LZMA2',
    chipEnc: 'AES-256-GCM', chipNoEnc: 'no password',
    chipRec: 'recovery {n}%', chipNoRec: 'no recovery',
    chipVol: 'volumes of {n} MB', chipNoVol: 'single file',
    chipCodecVal: 'codec: {c}',
    archEntries: 'files: {n}', archSize: 'archive: {s}', archEncrypted: 'encrypted', chipLocked: 'password required',
    outExtHint: 'The extension does not match the format: {ext} is required',
    extNeedFaw: 'The archive name must end with .faw',
    extNeedZip: 'For ZIP the archive name must end with .zip',
    badVolume: 'The volume size must be an integer between 0 and 1048576 MB',
    passTooLong: 'The password is longer than 1024 characters',
    elapsedOnly: 'Preparing the operation or running a phase with an unknown size.',
    progressStalled: 'No new progress data. The operation is still running.',
    progressWait: 'Fetching operation progress…',
    cancelOp: 'Cancel operation',
    cancelling: 'Cancelling…',
    cancelled: 'Operation cancelled',
    unpackedOkStats: 'Extracted into a new folder: {dest} · {size} in {t} · average {speed}',
    packedStats: 'Archive created: {out} · {t}',
    perSec: '/s',
    metricElapsed: 'Elapsed', metricSpeed: 'Speed', metricEta: 'Remaining', metricProcessed: 'Processed',
    activityTitle: 'Operation history', activitySub: 'Current browser session', activityClear: 'Clear',
    activityEmpty: 'Completed operations will appear here.', activityPrivacy: 'Passwords, tokens and full paths are never stored.',
    activityCount: '{n} operations', activityDone: 'Done', activityFailed: 'Failed', activityCancelled: 'Cancelled',
    activityPack: 'Packing', activityUnpack: 'Extraction', activityOpen: 'Archive check', activityPreview: 'Preview', activityBrowse: 'Folder read',
    activityProcessed: '{done} of {total}', activityAverage: '{speed} average', activityNow: 'Running',
    lockHintPass: 'The archive is password-protected: click “Enter password” to read the file list and extract it.',
    unlock: 'Enter password',
    passTitle: 'Archive password',
    passModalHint: 'The archive {name} is encrypted. Enter the password to open the file list. The password is not stored.',
    passModalHintUnpack: 'The archive {name} is encrypted. Enter the password to extract it. The password is not stored.',
    continueBtn: 'Continue',
    checking: 'Checking…',
    unlocked: 'Archive unlocked',
    netErr: 'Cannot reach the local Fawusk server. Check that the process is still running.',
    badResp: 'The server returned an invalid response',
    forbidden: 'Access denied: the session token is stale. Reopen the link from the terminal.',
    shortcuts: 'Keyboard shortcuts',
    kOpen: 'Open a file or archive',
    kPack: 'Pack the current folder or selection',
    kSearch: 'Jump to the list search',
    kPath: 'Jump to the path field',
    kUp: 'Go up one level',
    kBackspace: 'Go up one level from the list',
    kEnter: 'Open a folder or preview a file',
    kArrows: 'Move between rows',
    kCtrlA: 'Select all rows',
    kEsc: 'Close a dialog · clear selection · clear search',
    kF5: 'Refresh the current view',
    kNote: 'Work when the cursor is not in a text field (except Ctrl shortcuts and F5).',
    saving: 'Saving…',
    stopping: 'Stopping…',
    brFilterPh: 'Filter names in this folder…',
    brNoMatch: 'No matches in this folder',
    brFallback: 'Could not open the folder ({e}). Trying {path}.',
    mgrBtn: 'Archives',
    mgrTitle: 'Archive Manager',
    mgrCountAria: 'Archive Manager, in the list: {n}',
    mgrMenuAria: 'Archive actions',
    mgrListAria: 'Saved archives',
    mgrPrivacyNote: 'Passwords live only in this tab’s memory and are never saved. Only the title, path and timestamps are stored in the list.',
    mgrPwLabel: 'Password',
    mgrPwNote: 'not saved',
    mgrPassPh: 'password (not saved)',
    mgrPwSet: 'password set',
    mgrPwNone: 'no password',
    mgrActionsFor: 'Actions: {name}',
    mgrAddCurrent: 'Add current archive',
    mgrAddTip: 'Add the archive that is open right now to the list',
    mgrAddDisabled: 'Open an archive first — then you can add it to the list',
    mgrSavedCount: 'In the list: {n}',
    mgrEmptyTitle: 'No archives yet',
    mgrEmptyHint: 'Open an archive in Fawusk or press “Add current archive” and it will appear here. You can type the password right in the list: it stays in this tab’s memory only.',
    mgrOpenedAt: 'opened {d}',
    mgrAddedAt: 'added {d}',
    mgrMenuOpen: 'Open archive',
    mgrMenuUnpack: 'Extract…',
    mgrMenuCopy: 'Copy path',
    mgrMenuRename: 'Rename title',
    mgrMenuPass: 'Set password',
    mgrMenuRemove: 'Remove from list',
    mgrAddedOk: 'Archive added to the list',
    mgrUpdated: 'Archive entry updated',
    mgrRemoved: 'Removed from the list (the file was not deleted)',
    mgrRenamed: 'Title saved',
    mgrTitleEmpty: 'Enter a title',
    mgrRenameTitle: 'Archive title',
    mgrRenameLabel: 'Display title',
    mgrRenameHint: 'The title is used in the list only: the file on disk is not renamed. Path: {path}',
    mgrUnpackReady: 'Archive opened: check the destination folder and click “Extract all”.',
    mgrUnpackBlocked: 'Extraction is unavailable: the archive is locked or did not pass the CustomAV scan.',
    mgrMaxReached: 'The archive list limit is reached ({n})',
    editArchive: 'Edit',
    editArchiveTitle: 'Edit FAW 5 archive',
    updEditorLead: 'Changes are applied without repacking unchanged files. Archive: {name}',
    updArchiveContents: 'Archive contents',
    updSelectHint: 'Select a file or folder in the list, then delete, rename or replace it.',
    updNoEntries: 'No files in the archive',
    updDelete: 'Delete selected',
    updNewPath: 'New archive path',
    updRenameBtn: 'Rename',
    updReplaceSource: 'File on disk for replacement',
    updReplaceBtn: 'Replace selected file',
    updAddTitle: 'Add a file or folder',
    updSourceDisk: 'Source on disk',
    updArchivePath: 'Path inside archive (optional)',
    updAddBtn: 'Add to list',
    updPlanned: 'Planned changes',
    updPlannedEmpty: 'No changes yet.',
    updApply: 'Apply',
    updApplyN: 'Apply ({n})',
    updKindAdd: 'Add',
    updKindReplace: 'Replace',
    updKindDelete: 'Delete',
    updKindRename: 'Rename',
    updNoSelection: 'Select an item in the archive list',
    updNeedSource: 'Specify a file or folder on disk',
    updNeedNewName: 'Enter the new archive path',
    updSameName: 'The new path matches the current one',
    updReplaceDir: 'A folder cannot be replaced with a file',
    updCodec: 'Codec for new data',
    updCodecKeep: 'Keep unchanged',
    updLevel: 'Compression for new data',
    updLevelKeep: 'Keep unchanged',
    updPasswordNote: 'The password is not stored and is used for this operation only.',
    updEmpty: 'Add at least one change',
    updRunning: 'Updating FAW 5…',
    updDone: 'Archive updated',
    updDoneStats: 'Archive updated: reused {reused} chunks, new {created}, removed {removed}',
    updFailed: 'Could not update the archive',
    updDrop: 'Remove change',
    activityUpdate: 'Archive edit'
  });

  var FORMATS = ['faw5', 'faw4', 'faw4-zstd', 'faw4-lzma2', 'faw3', 'faw2', 'faw1', 'zip'];
  var PREFS_KEY = 'fawusk.ui.prefs.v1';
  var ACTIVITY_KEY = 'fawusk.ui.activity.v1';
  var ARCHIVES_KEY = 'fawusk.ui.archives.v1';
  var ACTIVITY_MAX = 20;
  var MGR_MAX = 100;
  var ROW_STEP = 400;

  var S = {
    lang: 'RU', version: '', home: '', settings: { cpu_threads: 0, memory_mib: 1024, language: 'RU' },
    kind: '', path: '', listing: null, entries: [], prefix: '', av: null, entriesError: '',
    password: '',
    entriesCode: '', encrypted: false, archiveMeta: null, fileInfo: null,
    sel: new Set(), sort: { col: 'name', desc: false }, busy: false,
    outTouched: false, unpackInit: false, filter: '', rowLimit: ROW_STEP, lastPackedOutput: '',
    activity: []
  };

  var currentRun = null, runSeq = 0;
  var busyPrevFocus = null;
  var modalSerial = 0, modalDismiss = null, lastFocus = null, queuedUpdate = null;
  var updPollTimer = null, updPollGen = 0, updView = null, UPD_POLL_MS = 350;
  var rowsCache = null;
  var pwSync = {};
  var mgrItems = [];
  var archivePw = new Map();
  var mgrOpen = false, mgrMenuPath = '', mgrMenuBtn = null, mgrPendingUnpack = '', mgrRenamePath = '';
  var updEd = null;

  function t(k, vars) {
    var d = I18N[String(S.lang || 'RU').toLowerCase()] || I18N.ru;
    var s = (d[k] !== undefined ? d[k] : (I18N.ru[k] !== undefined ? I18N.ru[k] : k));
    if (vars) { for (var v in vars) s = s.split('{' + v + '}').join(String(vars[v])); }
    return s;
  }
  function $(id) { return document.getElementById(id); }
  function esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, function (c) { return { '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]; });
  }
  function isAbort(e) { return !!e && (e.name === 'AbortError' || e.code === 20); }
  function apiErr(e) { return e && e.message ? e.message : String(e); }
  function apiErrorMessage(status, j, statusText) {
    if (j && j.error) {
      if (status === 403 && j.error === 'forbidden') return t('forbidden');
      return j.error;
    }
    if (status === 403) return t('forbidden');
    return statusText || t('badResp');
  }

  function api(path, body, opts) {
    opts = opts || {};
    var opt = { method: body === undefined ? 'GET' : 'POST', headers: { 'X-Fawusk-Token': TOKEN }, credentials: 'same-origin' };
    if (body !== undefined) { opt.headers['Content-Type'] = 'application/json'; opt.body = JSON.stringify(body); }
    if (opts.signal) opt.signal = opts.signal;
    if (opts.headers) { for (var hk in opts.headers) if (Object.prototype.hasOwnProperty.call(opts.headers, hk)) opt.headers[hk] = opts.headers[hk]; }
    return fetch(path, opt).then(function (r) {
      return r.text().then(function (txt) {
        var j = null;
        if (txt) { try { j = JSON.parse(txt); } catch (e) { j = null; } }
        if (!r.ok) {
          var er = new Error(apiErrorMessage(r.status, j, r.statusText));
          er.code = (j && j.code) || '';
          er.status = r.status;
          throw er;
        }
        if (j === null || typeof j !== 'object') { var be = new Error(t('badResp')); be.bad = true; throw be; }
        return j;
      });
    }, function (netErr) {
      if (isAbort(netErr) || (netErr && netErr.name === 'AbortError')) { var ae = new Error('aborted'); ae.name = 'AbortError'; throw ae; }
      var ne = new Error(t('netErr')); ne.network = true; throw ne;
    });
  }

  function settingCpu(s) {
    if (!s) return 0;
    var raw = (s.cpu_threads !== undefined && s.cpu_threads !== null) ? s.cpu_threads : s.cpu;
    var v = parseInt(raw, 10);
    return [0, 1, 2, 4].indexOf(v) >= 0 ? v : 0;
  }
  function settingMem(s) {
    if (!s) return 1024;
    var v = parseInt(s.memory_mib, 10);
    return [256, 512, 1024, 2048].indexOf(v) >= 0 ? v : 512;
  }
  function pluralRu(n, one, few, many) {
    var m10 = n % 10, m100 = n % 100;
    if (m10 === 1 && m100 !== 11) return one;
    if (m10 >= 2 && m10 <= 4 && (m100 < 12 || m100 > 14)) return few;
    return many;
  }
  function rowsLabel(n) {
    if (S.lang === 'RU') return n + ' ' + pluralRu(n, t('rowsOne'), t('rowsFew'), t('rowsMany'));
    return n + ' ' + (n === 1 ? t('rowsOne') : t('rowsMany'));
  }
  function fmtDur(ms) {
    var total = Math.max(0, Math.round((Number(ms) || 0) / 1000));
    var h = Math.floor(total / 3600), m = Math.floor((total % 3600) / 60), s = total % 60;
    function p(x) { return (x < 10 ? '0' : '') + x; }
    return h > 0 ? (h + ':' + p(m) + ':' + p(s)) : (p(m) + ':' + p(s));
  }
  function fmtSpeed(bps) {
    if (!isFinite(bps) || bps <= 0) return '';
    var unit = t('kb'), v = bps / 1024;
    if (v >= 1024) { v /= 1024; unit = t('mb'); }
    if (v >= 1024) { v /= 1024; unit = t('gb'); }
    var s = v >= 100 ? v.toFixed(0) : v.toFixed(2);
    if (S.lang === 'RU') s = s.replace('.', ',');
    return s + ' ' + unit + t('perSec');
  }
  function joinPath(dir, name) {
    if (!dir) return name;
    var last = dir[dir.length - 1];
    var sep = (dir.indexOf('\\') >= 0 && dir.indexOf('/') < 0) ? '\\' : '/';
    if (last === '/' || last === '\\') return dir + name;
    return dir + sep + name;
  }
  function dirname(p) {
    p = String(p || '');
    var i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\'));
    if (i < 0) return '.';
    if (i === 0) return p[0];
    return p.slice(0, i);
  }
  function basename(p) { p = String(p || ''); var i = Math.max(p.lastIndexOf('/'), p.lastIndexOf('\\')); return i < 0 ? p : p.slice(i + 1); }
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
    if (S.lang === 'RU') return p(d.getDate()) + '.' + p(d.getMonth() + 1) + '.' + d.getFullYear() + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
    return d.getFullYear() + '-' + p(d.getMonth() + 1) + '-' + p(d.getDate()) + ' ' + p(d.getHours()) + ':' + p(d.getMinutes());
  }
  function iconFor(kind) {
    var m = { folder: 'i-folder', archive: 'i-archive', image: 'i-image', video: 'i-video', audio: 'i-audio', pdf: 'i-pdf', code: 'i-code', document: 'i-doc', spreadsheet: 'i-doc', presentation: 'i-doc', application: 'i-app', text: 'i-text', font: 'i-file', data: 'i-file', file: 'i-file' };
    return m[kind] || 'i-file';
  }
  function iconHTML(kind) { return '<svg class="ico" aria-hidden="true"><use href="#' + iconFor(kind) + '"/></svg>'; }
  function chip(text, cls) { return '<span class="chip' + (cls ? ' ' + cls : '') + '">' + esc(text) + '</span>'; }
  function safeUrl(u) { u = String(u || ''); return /^https?:\/\//i.test(u) ? u : ''; }

  /* ---------------- Toasts ---------------- */
  function toast(msg, kind) {
    var host = $('toasts');
    if (!host) return;
    kind = kind || 'info';
    var el = document.createElement('div');
    el.className = 'toast ' + kind;
    el.setAttribute('role', kind === 'err' ? 'alert' : 'status');
    var ico = document.createElement('span');
    ico.className = 'toast-ico';
    ico.setAttribute('aria-hidden', 'true');
    ico.innerHTML = '<svg class="ico"><use href="#' + (kind === 'err' ? 'i-alert' : (kind === 'ok' ? 'i-check' : 'i-info')) + '"/></svg>';
    var txt = document.createElement('span');
    txt.className = 'toast-msg';
    txt.textContent = msg;
    var x = document.createElement('button');
    x.type = 'button';
    x.className = 'toast-x';
    x.setAttribute('aria-label', t('dismiss'));
    x.title = t('dismiss');
    x.innerHTML = '<svg class="ico" aria-hidden="true"><use href="#i-x"/></svg>';
    el.appendChild(ico); el.appendChild(txt); el.appendChild(x);
    var closed = false, timer = 0, left = kind === 'err' ? 8000 : 4500, start = Date.now();
    function close() {
      if (closed) return;
      closed = true;
      clearTimeout(timer);
      el.classList.add('out');
      setTimeout(function () { if (el.parentNode) el.parentNode.removeChild(el); }, 240);
    }
    function arm() { start = Date.now(); clearTimeout(timer); timer = setTimeout(close, left); }
    function hold() { clearTimeout(timer); left = Math.max(1200, left - (Date.now() - start)); }
    x.addEventListener('click', function (e) { e.stopPropagation(); close(); });
    el.addEventListener('click', close);
    el.addEventListener('mouseenter', hold);
    el.addEventListener('mouseleave', arm);
    host.appendChild(el);
    while (host.children.length > 3) host.removeChild(host.firstChild);
    arm();
  }

  /* ---------------- Busy overlay + cancellable jobs ---------------- */
  function newOperationID() {
    var b = null;
    try { b = new Uint8Array(16); crypto.getRandomValues(b); } catch (e) { b = null; }
    if (b) {
      var s = '';
      for (var i = 0; i < b.length; i++) s += (b[i] + 256).toString(16).slice(1);
      return 'web-' + s;
    }
    return 'web-' + Date.now().toString(36) + '-' + (++runSeq).toString(36) + '-fallback';
  }
  function safeActivityName(value) {
    value = String(value || '').replace(/[\\/]+$/, '');
    var name = basename(value);
    if (!name || name === '/' || name === '.') return '';
    return name.slice(0, 120);
  }
  function safeActivityNumber(value) {
    var n = Number(value);
    return isFinite(n) && n >= 0 ? Math.min(n, Number.MAX_SAFE_INTEGER || 9007199254740991) : 0;
  }
  function sanitizeActivityRow(x) {
    if (!x || typeof x !== 'object') return null;
    var kinds = { pack: 1, unpack: 1, preview: 1, browse: 1, open: 1, update: 1 };
    var statuses = { done: 1, failed: 1, cancelled: 1 };
    if (!Object.prototype.hasOwnProperty.call(kinds, x.kind) ||
        !Object.prototype.hasOwnProperty.call(statuses, x.status)) return null;
    var at = Number(x.at);
    if (!isFinite(at) || at <= 0) return null;
    return {
      kind: x.kind,
      input: safeActivityName(x.input),
      output: safeActivityName(x.output),
      name: safeActivityName(x.name),
      status: x.status,
      at: Math.min(at, Number.MAX_SAFE_INTEGER || 9007199254740991),
      elapsed: safeActivityNumber(x.elapsed),
      bytes: safeActivityNumber(x.bytes),
      rate: safeActivityNumber(x.rate)
    };
  }
  function loadActivity() {
    var rows = null;
    try { rows = JSON.parse(sessionStorage.getItem(ACTIVITY_KEY) || 'null'); } catch (e) { rows = null; }
    if (!Array.isArray(rows)) rows = [];
    S.activity = rows.map(sanitizeActivityRow).filter(function (x) { return x !== null; }).slice(0, ACTIVITY_MAX);
    saveActivity();
  }
  function saveActivity() {
    var rows = (S.activity || []).map(sanitizeActivityRow).filter(function (x) { return x !== null; }).slice(0, ACTIVITY_MAX);
    S.activity = rows;
    try { sessionStorage.setItem(ACTIVITY_KEY, JSON.stringify(rows)); } catch (e) {}
  }
  function activityKindLabel(kind) {
    return t(kind === 'pack' ? 'activityPack' : kind === 'unpack' ? 'activityUnpack' : kind === 'preview' ? 'activityPreview' : kind === 'browse' ? 'activityBrowse' : kind === 'update' ? 'activityUpdate' : 'activityOpen');
  }
  function activityStatusLabel(status) {
    return t(status === 'failed' ? 'activityFailed' : status === 'cancelled' ? 'activityCancelled' : 'activityDone');
  }
  function renderActivity() {
    var list = $('activityList'), empty = $('activityEmpty'), count = $('activityCount'), clear = $('activityClear');
    if (!list || !empty) return;
    var rows = S.activity || [];
    empty.classList.toggle('hidden', rows.length > 0);
    list.classList.toggle('hidden', rows.length === 0);
    if (count) count.textContent = rows.length ? t('activityCount', { n: rows.length }) : '';
    if (clear) clear.disabled = rows.length === 0;
    var html = '';
    for (var i = 0; i < rows.length; i++) {
      var x = rows[i], meta = [];
      if (x.bytes > 0) meta.push(fmtBytes(x.bytes, true));
      if (x.elapsed > 0) meta.push(fmtDur(x.elapsed));
      if (x.rate > 0) meta.push(t('activityAverage', { speed: fmtBytes(x.rate, true) + t('perSec') }));
      var when = '';
      try { when = new Date(x.at).toLocaleTimeString(S.lang === 'RU' ? 'ru-RU' : 'en-US', { hour: '2-digit', minute: '2-digit' }); } catch (e) {}
      var names = x.input && x.output ? x.input + ' → ' + x.output : (x.output || x.input || x.name || '');
      html += '<li class="activity-item ' + esc(x.status) + '"><span class="activity-mark" aria-hidden="true"></span>' +
        '<div class="activity-main"><div class="activity-name"><strong>' + esc(activityKindLabel(x.kind)) + '</strong>' + (names ? '<span>' + esc(names) + '</span>' : '') + '</div>' +
        '<div class="activity-meta">' + esc(meta.join(' · ') || '—') + '</div></div>' +
        '<div class="activity-result"><span>' + esc(activityStatusLabel(x.status)) + '</span><time>' + esc(when) + '</time></div></li>';
    }
    list.innerHTML = html;
  }
  function addActivity(run, status) {
    if (!run || run.recorded || !run.kind) return;
    run.recorded = true;
    var bytes = run.finalDone > 0 ? run.finalDone : 0;
    var rate = bytes > 0 && run.elapsedMs > 0 ? bytes / (run.elapsedMs / 1000) : 0;
    S.activity.unshift({ kind: run.kind, input: run.safeInput || '', output: run.safeOutput || run.safeName || '', status: status || 'done', at: Date.now(), elapsed: run.elapsedMs || 0, bytes: bytes, rate: rate });
    if (S.activity.length > ACTIVITY_MAX) S.activity.length = ACTIVITY_MAX;
    saveActivity();
    renderActivity();
  }
  function setInert(on) {
    var els = [document.querySelector('header.top'), document.querySelector('main.wrap'), $('modal')];
    for (var i = 0; i < els.length; i++) {
      var el = els[i];
      if (!el) continue;
      if (on) {
        el.setAttribute('data-inert', '1');
        if ('inert' in el) el.inert = true; else el.setAttribute('aria-hidden', 'true');
      } else if (el.getAttribute('data-inert') === '1') {
        el.removeAttribute('data-inert');
        if ('inert' in el) el.inert = false; else el.removeAttribute('aria-hidden');
      }
    }
  }
  function startRun(opts) {
    opts = opts || {};
    if (currentRun) stopRunProgress(currentRun);
    var run = {
      id: ++runSeq, operationID: newOperationID(), start: Date.now(), elapsedMs: 0, ctrl: null, signal: undefined,
      kind: opts.kind || '', safeName: safeActivityName(opts.safeName || opts.detail),
      safeInput: safeActivityName(opts.input), safeOutput: safeActivityName(opts.output), recorded: false, finalDone: 0,
      cancelled: false, timer: 0, progress: !!opts.progress,
      progStopped: true, progTimer: 0, progCtrl: null, progSeq: 0,
      lastNote: null, lastDet: null, lastPct: null, lastPctText: null
    };
    if (opts.cancel && typeof AbortController !== 'undefined') {
      try { run.ctrl = new AbortController(); run.signal = run.ctrl.signal; } catch (e) { run.ctrl = null; run.signal = undefined; }
    }
    currentRun = run;
    S.busy = true;
    busyPrevFocus = document.activeElement;
    var b = $('busy'), cb = $('busyCancel');
    $('busyText').textContent = opts.title || '';
    var det = $('busyDetail');
    det.textContent = opts.detail || '';
    det.classList.toggle('hidden', !opts.detail);
    $('busyTime').textContent = fmtDur(0);
    $('busySpeed').textContent = '—'; $('busyEta').textContent = '—'; $('busyProcessed').textContent = '—';
    var bar = $('busyBar'), fill = $('busyBarFill');
    if (bar) { bar.classList.remove('det'); bar.removeAttribute('aria-valuenow'); }
    if (fill) fill.style.width = '0%';
    var initNote = t(run.progress ? 'progressWait' : 'elapsedOnly');
    $('busyNote').textContent = initNote;
    run.lastNote = initNote; run.lastDet = false;
    cb.classList.toggle('hidden', !run.ctrl);
    cb.disabled = false;
    cb.textContent = t('cancelOp');
    b.classList.remove('hidden');
    document.body.classList.add('is-busy');
    setInert(true);
    run.timer = setInterval(function () {
      if (currentRun === run) $('busyTime').textContent = fmtDur(Date.now() - run.start);
    }, 250);
    try { if (run.ctrl && !cb.classList.contains('hidden')) cb.focus(); else b.focus(); } catch (e) {}
    if (run.progress) startRunProgress(run);
    return run;
  }
  function isCurrentRun(run) { return !!run && currentRun === run; }
  function endRun(run, status) {
    if (!run) return;
    stopRunProgress(run);
    if (run.timer) { clearInterval(run.timer); run.timer = 0; }
    run.elapsedMs = Date.now() - run.start;
    addActivity(run, status || (run.cancelled ? 'cancelled' : 'done'));
    if (currentRun !== run) return;
    currentRun = null;
    S.busy = false;
    $('busy').classList.add('hidden');
    document.body.classList.remove('is-busy');
    setInert(false);
    var pf = busyPrevFocus;
    busyPrevFocus = null;
    if (pf && pf.focus && document.body.contains(pf) && !pf.disabled && pf.offsetParent !== null) {
      try { pf.focus({ preventScroll: true }); } catch (e) { try { pf.focus(); } catch (e2) {} }
    }
    setTimeout(maybeShowQueuedUpdate, 60);
  }
  function cancelRun() {
    var run = currentRun;
    if (!run || !run.ctrl || run.cancelled) return;
    run.cancelled = true;
    var cb = $('busyCancel');
    if (cb) { cb.disabled = true; cb.textContent = t('cancelling'); }
    try { run.ctrl.abort(); } catch (e) {}
    endRun(run, 'cancelled');
    toast(t('cancelled'));
  }

  /* ---------------- Live work progress (/api/progress) ---------------- */
  var PROGRESS_FIRST_MS = 400, PROGRESS_POLL_MS = 450;

  function applyBusyProgress(run, pct, noteText) {
    noteText = noteText || '';
    if (run.lastNote !== noteText) {
      run.lastNote = noteText;
      var n = $('busyNote');
      if (n) n.textContent = noteText;
    }
    var det = pct != null;
    if (run.lastDet !== det) {
      run.lastDet = det;
      var bar = $('busyBar');
      if (bar) {
        bar.classList.toggle('det', det);
        if (!det) bar.removeAttribute('aria-valuenow');
      }
    }
    var f = $('busyBarFill');
    if (det) {
      var q = Math.round(pct * 10) / 10;
      if (run.lastPct !== q) {
        run.lastPct = q;
        if (f) f.style.width = q + '%';
        var b2 = $('busyBar');
        if (b2) b2.setAttribute('aria-valuenow', String(Math.round(pct)));
      }
    } else if (run.lastPct !== null) {
      run.lastPct = null;
      if (f) f.style.width = '0%';
    }
  }

  function applyRunProgress(run, j) {
    var active = j.active === true;
    var total = Number(j.total);
    var pct = Number(j.percent);
    var text = typeof j.text === 'string' ? j.text.replace(/\s+/g, ' ').trim() : '';
    var hasTotal = j.total !== null && j.total !== undefined && isFinite(total) && total > 0;
    var hasPercent = j.percent !== null && j.percent !== undefined && isFinite(pct);
    var done = Number(j.done), rate = Number(j.rate_bps), eta = Number(j.eta_ms), stalled = j.stalled === true;
    run.finalDone = isFinite(done) && done > 0 ? done : run.finalDone;
    $('busySpeed').textContent = !stalled && isFinite(rate) && rate > 0 ? fmtBytes(rate, true) + t('perSec') : '—';
    $('busyEta').textContent = !stalled && isFinite(eta) && eta >= 0 ? fmtDur(eta) : '—';
    $('busyProcessed').textContent = hasTotal && isFinite(done) ? (fmtBytes(done, true) + ' / ' + fmtBytes(total, true)) : (isFinite(done) && done > 0 ? fmtBytes(done, true) : '—');
    if (active && hasTotal && hasPercent) {
      applyBusyProgress(run, Math.max(0, Math.min(100, pct)), text || t('progressWait'));
    } else {
      applyBusyProgress(run, null, stalled ? t('progressStalled') : ((active && text) ? text : t('elapsedOnly')));
    }
  }

  function failRunProgress(run) {
    run.progStopped = true;
    run.progSeq++;
    if (run.progTimer) { clearTimeout(run.progTimer); run.progTimer = 0; }
    if (run.progCtrl) { var c = run.progCtrl; run.progCtrl = null; try { c.abort(); } catch (e) {} }
    if (isCurrentRun(run)) applyBusyProgress(run, null, t('elapsedOnly'));
  }

  function stopRunProgress(run) {
    if (!run) return;
    run.progStopped = true;
    run.progSeq++;
    if (run.progTimer) { clearTimeout(run.progTimer); run.progTimer = 0; }
    if (run.progCtrl) { var c = run.progCtrl; run.progCtrl = null; try { c.abort(); } catch (e) {} }
  }

  function pollRunProgress(run) {
    if (!isCurrentRun(run) || run.progStopped) return;
    var seq = ++run.progSeq;
    var pc = null;
    if (typeof AbortController !== 'undefined') { try { pc = new AbortController(); } catch (e) { pc = null; } }
    run.progCtrl = pc;
    var popts = pc ? { signal: pc.signal } : {};
    api('/api/progress?id=' + encodeURIComponent(run.operationID), undefined, popts).then(function (j) {
      if (run.progCtrl === pc) run.progCtrl = null;
      if (!isCurrentRun(run) || run.progStopped || seq !== run.progSeq) return;
      if (!j || typeof j !== 'object' || j.ok === false) { failRunProgress(run); return; }
      applyRunProgress(run, j);
      if (!run.progStopped && isCurrentRun(run)) {
        run.progTimer = setTimeout(function () { run.progTimer = 0; pollRunProgress(run); }, PROGRESS_POLL_MS);
      }
    }).catch(function (e) {
      if (run.progCtrl === pc) run.progCtrl = null;
      if (!isCurrentRun(run) || run.progStopped || seq !== run.progSeq) return;
      if (isAbort(e)) return;
      failRunProgress(run);
    });
  }

  function startRunProgress(run) {
    if (!run || !run.progress) return;
    run.progStopped = false;
    run.progSeq++;
    run.progTimer = setTimeout(function () { run.progTimer = 0; pollRunProgress(run); }, PROGRESS_FIRST_MS);
  }

  /* ---------------- Password field widgets (never persisted) ---------------- */
  function updatePwVis(id) {
    var inp = $(id);
    if (!inp) return;
    var eye = document.querySelector('[data-pw-eye="' + id + '"]');
    var wrap = inp.parentNode;
    if (wrap && wrap.classList) wrap.classList.toggle('has-val', inp.value.length > 0);
    if (eye) {
      var shown = inp.type === 'text';
      var label = t(shown ? 'hidePass' : 'showPass');
      eye.setAttribute('aria-label', label);
      eye.setAttribute('title', label);
      eye.setAttribute('aria-pressed', shown ? 'true' : 'false');
      var use = eye.querySelector('use');
      if (use) use.setAttribute('href', shown ? '#i-eye-off' : '#i-eye');
    }
  }
  function setupPwField(id, onChange) {
    var inp = $(id);
    if (!inp) return null;
    var eye = document.querySelector('[data-pw-eye="' + id + '"]');
    var clr = document.querySelector('[data-pw-clear="' + id + '"]');
    function sync() {
      updatePwVis(id);
      if (clr) clr.classList.toggle('hidden', !inp.value.length);
      if (onChange) onChange();
    }
    inp.addEventListener('input', sync);
    if (eye) eye.addEventListener('click', function () {
      var show = inp.type === 'password';
      inp.type = show ? 'text' : 'password';
      updatePwVis(id);
      inp.focus();
      try { var n = inp.value.length; if (inp.setSelectionRange) inp.setSelectionRange(n, n); } catch (e) {}
    });
    if (clr) clr.addEventListener('click', function () {
      inp.value = '';
      inp.type = 'password';
      sync();
      inp.focus();
    });
    pwSync[id] = { sync: sync, reset: function () { inp.value = ''; inp.type = 'password'; sync(); } };
    sync();
    return pwSync[id];
  }
  function setPwValue(id, val) {
    var inp = $(id);
    if (!inp) return;
    inp.value = val;
    if (!val) inp.type = 'password';
    if (pwSync[id]) pwSync[id].sync(); else updatePwVis(id);
  }
  function refreshPwUI() {
    ['packPassword', 'unpackPassword', 'askPass'].forEach(function (id) {
      var inp = $(id);
      if (!inp) return;
      updatePwVis(id);
      var clr = document.querySelector('[data-pw-clear="' + id + '"]');
      if (clr) clr.classList.toggle('hidden', !inp.value.length);
    });
  }
  function pwScore(v) {
    if (!v) return 0;
    if (v.length < 8) return 1;
    var pts = 1;
    if (v.length >= 12) pts++;
    if (v.length >= 16) pts++;
    if (/[a-zа-яё]/.test(v) && /[A-ZА-ЯЁ]/.test(v)) pts++;
    if (/\d/.test(v)) pts++;
    if (/[^\wа-яёА-ЯЁ\s]/.test(v)) pts++;
    if (/^(password|passwd|qwerty|123456|12345678|пароль|fawusk)/i.test(v)) pts = Math.min(pts, 1);
    if (pts <= 2) return 1;
    if (pts === 3) return 2;
    if (pts === 4) return 3;
    return 4;
  }

  /* ---------------- Preferences (no passwords, paths or tokens) ---------------- */
  function loadPrefs() {
    var p = null;
    try { p = JSON.parse(localStorage.getItem(PREFS_KEY) || 'null'); } catch (e) { p = null; }
    if (!p || typeof p !== 'object') return;
    if (FORMATS.indexOf(p.format) >= 0) $('format').value = p.format;
    if (['1', '6', '9'].indexOf(String(p.level)) >= 0) $('level').value = String(p.level);
    if (['0', '1', '2', '3', '5'].indexOf(String(p.recovery)) >= 0) $('packRecovery').value = String(p.recovery);
    var vol = parseInt(p.volume, 10);
    if (isFinite(vol) && vol >= 0 && vol <= 1048576) $('packVolume').value = vol > 0 ? String(vol) : '';
  }
  function savePrefs() {
    var vol = parseInt($('packVolume').value, 10);
    try {
      localStorage.setItem(PREFS_KEY, JSON.stringify({
        format: $('format').value,
        level: parseInt($('level').value, 10) || 6,
        recovery: parseInt($('packRecovery').value, 10) || 0,
        volume: (isFinite(vol) && vol > 0 && vol <= 1048576) ? vol : 0
      }));
    } catch (e) {}
  }

  function applyI18n() {
    document.documentElement.lang = S.lang === 'RU' ? 'ru' : 'en';
    var nodes = document.querySelectorAll('[data-i18n]');
    for (var i = 0; i < nodes.length; i++) { nodes[i].textContent = t(nodes[i].getAttribute('data-i18n')); }
    var ph = document.querySelectorAll('[data-i18n-placeholder]');
    for (var j = 0; j < ph.length; j++) { ph[j].setAttribute('placeholder', t(ph[j].getAttribute('data-i18n-placeholder'))); }
    var ar = document.querySelectorAll('[data-i18n-aria]');
    for (var k = 0; k < ar.length; k++) { ar[k].setAttribute('aria-label', t(ar[k].getAttribute('data-i18n-aria'))); }
    var tt = document.querySelectorAll('[data-i18n-title]');
    for (var m = 0; m < tt.length; m++) { tt[m].setAttribute('title', t(tt[m].getAttribute('data-i18n-title'))); }
    $('ver').textContent = S.version;
    $('lang').value = S.lang;
    $('footL').textContent = t('footL');
    $('footR').textContent = t('footR');
    document.title = S.version ? ('Fawusk ' + S.version) : 'Fawusk';
    mgrRefreshUI();
  }

  /* ---------------- Rows / filtering / sorting ---------------- */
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
        if (!rows[key]) { rows[key] = { name: key, label: rel.slice(0, k), dir: true, size_known: false, date_known: false, kind: 'folder', key: key }; order.push(key); }
      } else {
        var key2 = a.name;
        if (rows[key2]) continue;
        rows[key2] = { name: a.name, label: rel, dir: !!a.dir, size: a.size, size_known: !!a.size_known, modified: a.modified, date_known: !!a.date_known, kind: a.kind || (a.dir ? 'folder' : 'file'), key: key2 };
        order.push(key2);
      }
    }
    var out = [];
    for (var j = 0; j < order.length; j++) out.push(rows[order[j]]);
    return out;
  }
  function sortedRows() {
    if (rowsCache) return rowsCache;
    var rows = [];
    if (S.kind === 'dir' && S.listing) {
      rows = (S.listing.entries || []).map(function (e) {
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
      if (c === 0) {
        var an = a.name.toLowerCase(), bn = b.name.toLowerCase();
        c = an < bn ? -1 : (an > bn ? 1 : 0);
      }
      return S.sort.desc ? -c : c;
    });
    rowsCache = rows;
    return rows;
  }
  function filteredRows(all) {
    var q = String(S.filter || '').trim().toLowerCase();
    if (!q) return all;
    var out = [];
    for (var i = 0; i < all.length; i++) if (String(all[i].label || all[i].name).toLowerCase().indexOf(q) >= 0) out.push(all[i]);
    return out;
  }
  function invalidateRows() { rowsCache = null; }
  function packCount() { return S.kind === 'dir' ? S.sel.size : 0; }

  function renderCrumbs() {
    var c = $('crumbs');
    if (S.kind === 'dir' && S.listing) {
      var parts = String(S.listing.path || '').split('/').filter(Boolean);
      var html = '<button type="button" data-dir="/">/</button>';
      var acc = '';
      parts.forEach(function (p, i) {
        acc += '/' + p;
        if (i === parts.length - 1) html += '<span class="cur" aria-current="page">' + esc(p) + '</span>';
        else html += '<span class="sep" aria-hidden="true">›</span><button type="button" data-dir="' + esc(acc) + '">' + esc(p) + '</button>';
      });
      c.innerHTML = html;
      return;
    }
    if (S.kind === 'archive') {
      var html2 = '<button type="button" data-prefix="">' + esc(basename(S.path)) + '</button>';
      if (S.prefix) {
        var segs = S.prefix.replace(/\/$/, '').split('/');
        var pre = '';
        segs.forEach(function (p, i) {
          pre += p + '/';
          if (i === segs.length - 1) html2 += '<span class="sep" aria-hidden="true">›</span><span class="cur" aria-current="page">' + esc(p) + '</span>';
          else html2 += '<span class="sep" aria-hidden="true">›</span><button type="button" data-prefix="' + esc(pre) + '">' + esc(p) + '</button>';
        });
      }
      c.innerHTML = html2;
      return;
    }
    c.innerHTML = '<span class="cur">' + esc(S.path ? basename(S.path) : 'Fawusk') + '</span>';
  }

  function isLockedCode() { return S.entriesCode === 'password_required' || S.entriesCode === 'wrong_password'; }
  function isFaw5Archive() { return S.kind === 'archive' && !!S.av && Number(S.av.format_version) === 5; }
  function stateKey() {
    if (S.kind !== 'archive') return 'info';
    if (!S.av) return 'incomplete';
    var st = S.av.state;
    if (st === 'blocked') return 'blocked';
    if (st === 'test' || st === 'review' || st === 'clear') return st;
    return 'incomplete';
  }
  function renderStatus() {
    var card = $('statusCard');
    card.classList.remove('hidden', 'clear', 'review', 'test', 'blocked', 'incomplete', 'info');
    var title = $('statusTitle'), sub = $('statusSub'), btnReport = $('btnReport'), btnUnlock = $('btnUnlock');
    var locked = S.kind === 'archive' && isLockedCode();
    btnUnlock.classList.toggle('hidden', !locked);
    if (locked) $('btnUnlockLabel').textContent = t('unlock');
    if (S.kind !== 'archive') {
      var st0 = stateKey();
      if (st0 !== 'info') card.classList.add(st0);
      title.textContent = t('avIntro');
      sub.textContent = t('avIntroSub');
      btnReport.classList.add('hidden');
      return;
    }
    if (locked) {
      card.classList.add(S.entriesCode === 'wrong_password' ? 'blocked' : 'incomplete');
      title.textContent = S.entriesCode === 'wrong_password' ? t('wrongPass') : t('passNeeded');
      sub.textContent = t('unlockHint');
      btnReport.classList.toggle('hidden', !S.av);
      return;
    }
    var st = stateKey();
    if (st !== 'info') card.classList.add(st);
    btnReport.classList.toggle('hidden', !S.av);
    if (!S.av) { title.textContent = t('notScanned'); sub.textContent = S.entriesError ? t('entriesErr') + S.entriesError : ''; return; }
    title.textContent = S.av.label || t(st);
    var n = (S.av.files || []).length;
    var cov = S.av.coverage_line ? ' · ' + S.av.coverage_line : '';
    sub.textContent = t('scannedN', { n: n }) + cov;
  }

  function setSortTh(id, col, arrId) {
    var th = document.querySelector('.tbl thead th[data-sort="' + col + '"]');
    if (th) th.setAttribute('aria-sort', S.sort.col === col ? (S.sort.desc ? 'descending' : 'ascending') : 'none');
    var ar = $(arrId);
    if (ar) ar.textContent = S.sort.col === col ? (S.sort.desc ? '▼' : '▲') : '';
  }

  function renderTable() {
    var all = sortedRows();
    var rows = filteredRows(all);
    var total = all.length, shown = rows.length;
    var tb = $('rows'), empty = $('empty'), listMeta = $('listMeta');
    var selCount = S.sel.size;
    var meta = '';
    if (S.kind === 'dir' || S.kind === 'archive') {
      if (total) {
        meta = rowsLabel(total);
        if (String(S.filter).trim() && shown !== total) meta += ' · ' + t('shownOf', { n: shown, m: total });
        if (selCount) meta += ' · ' + t('selCount', { n: selCount });
      }
    }
    listMeta.textContent = meta;
    setSortTh('name', 'name', 'arrName');
    setSortTh('size', 'size', 'arrSize');
    setSortTh('date', 'date', 'arrDate');
    function showEmpty(title, hint) {
      tb.innerHTML = '';
      empty.classList.remove('hidden');
      $('emptyTitle').textContent = title;
      $('emptyHint').textContent = hint || '';
    }
    if (S.kind === '') { showEmpty(t('welcomeTitle'), t('welcomeHint')); return; }
    if (S.kind === 'file') { showEmpty(t('plainFile'), t('plainFileHint')); return; }
    if (!total) {
      if (S.kind === 'archive' && isLockedCode()) showEmpty(S.entriesCode === 'wrong_password' ? t('wrongPass') : t('passNeeded'), t('unlockHint'));
      else if (S.kind === 'dir') showEmpty(t('emptyDir'), '');
      else showEmpty(t('emptyArchiveDir'), S.prefix ? '' : (S.entriesError ? t('entriesErr') + S.entriesError : ''));
      return;
    }
    if (!shown) { showEmpty(t('noMatchTitle'), t('noMatchHint')); return; }
    empty.classList.add('hidden');
    var limit = Math.min(shown, Math.max(1, S.rowLimit));
    var html = '';
    for (var i = 0; i < limit; i++) {
      var r = rows[i];
      var sel = S.sel.has(r.key);
      var label = r.label || r.name;
      html += '<tr' + (sel ? ' class="sel" aria-selected="true"' : '') + ' data-key="' + esc(r.key) + '">' +
        '<td class="col-name"><div class="cell-name">' + iconHTML(r.kind) + '<span class="nm" title="' + esc(r.name) + '">' + esc(label) + '</span></div></td>' +
        '<td class="col-size">' + esc(r.dir ? '—' : fmtBytes(r.size, r.size_known)) + '</td>' +
        '<td class="col-date">' + esc(fmtDate(r.modified, r.date_known)) + '</td></tr>';
    }
    if (shown > limit) {
      html += '<tr class="more-row"><td colspan="3"><button type="button" class="btn ghost sm" data-more="1">' + esc(t('moreRows', { n: shown - limit })) + '</button></td></tr>';
    }
    tb.innerHTML = html;
  }

  function showListAlert(msg) {
    var box = $('listAlert');
    if (!box) return;
    $('listAlertText').textContent = msg;
    box.classList.remove('hidden');
  }
  function clearListAlert() {
    var box = $('listAlert');
    if (box) box.classList.add('hidden');
  }
  function clearFilter(refocus) {
    S.filter = '';
    S.rowLimit = ROW_STEP;
    var fi = $('filterInput');
    if (fi) { fi.value = ''; if (refocus) fi.focus(); }
    var fc = $('filterClear'); if (fc) fc.classList.add('hidden');
    renderTable();
  }
  function filterActive() { return String(S.filter || '').trim().length > 0; }

  function defaultOutput() {
    var base;
    if (S.kind === 'dir') base = basename(String(S.path || '').replace(/\/+$/, '')) || 'Fawusk-archive';
    else { base = basename(S.path); var e = extOf(base); if (e) base = base.slice(0, base.length - e.length); }
    var ext = $('format').value === 'zip' ? '.zip' : '.faw';
    var dir = dirname(S.path || '');
    var cand = joinPath(dir, base + ext);
    if (S.lastPackedOutput && dirname(S.lastPackedOutput) === dir && extOf(S.lastPackedOutput).toLowerCase() === ext) {
      var lb = basename(S.lastPackedOutput), le = extOf(lb);
      if (le) lb = lb.slice(0, lb.length - le.length);
      if (lb === base) cand = joinPath(dir, base + '-2' + ext);
      else {
        var m = /^(.*)-(\d+)$/.exec(lb);
        if (m && m[1] === base) cand = joinPath(dir, base + '-' + (parseInt(m[2], 10) + 1) + ext);
      }
    }
    return cand;
  }
  function suggestUnpackName() {
    var b = basename(S.path); var e = extOf(b);
    var vm = /^(.*)\.faw\.\d{3}$/i.exec(b);
    if (vm) b = vm[1];
    else if (e) b = b.slice(0, b.length - e.length);
    return joinPath(dirname(S.path), b + '-unpacked');
  }
  function nextDestName(d) {
    var m = /^(.*?)(?:-(\d+))?$/.exec(String(d));
    var base = m ? m[1] : String(d);
    var n = m && m[2] ? (parseInt(m[2], 10) || 1) : 1;
    return base + '-' + (n + 1);
  }
  function formatName(fmt) {
    switch (fmt) {
      case 'faw5': return 'FAW 5 · dedup';
      case 'faw4': return 'FAW 4 · auto';
      case 'faw4-zstd': return 'FAW 4 · Zstd';
      case 'faw4-lzma2': return 'FAW 4 · LZMA2';
      case 'faw3': return 'FAW 3';
      case 'faw2': return 'FAW 2';
      case 'faw1': return 'FAW 1';
      case 'zip': return 'ZIP';
    }
    return String(fmt || '');
  }
  function levelName(v) { return v === '1' ? t('lvlFast') : (v === '9' ? t('lvlMax') : t('lvlGood')); }

  function updatePwMeter() {
    var inp = $('packPassword'), meter = $('packPwMeter'), hint = $('packPwHint');
    if (!inp || !meter || !hint) return;
    var v = inp.value;
    if (!v) { meter.classList.add('hidden'); meter.removeAttribute('data-level'); hint.textContent = ''; return; }
    var lvl = pwScore(v);
    meter.classList.remove('hidden');
    meter.setAttribute('data-level', String(lvl));
    hint.textContent = t(['', 'pwWeak', 'pwFair', 'pwGood', 'pwStrong'][lvl]) + ' · ' + (lvl <= 1 ? t('pwHintShort') : t('pwTip'));
  }
  function renderPackExtras(cnt) {
    var fmt = $('format').value;
    var out = $('packOut').value.trim();
    var need = fmt === 'zip' ? '.zip' : '.faw';
    var bad = !!out && out.toLowerCase().slice(-need.length) !== need;
    var hint = $('packOutHint');
    if (hint) {
      if (bad) { hint.textContent = t('outExtHint', { ext: need }); hint.classList.remove('hidden'); }
      else { hint.textContent = ''; hint.classList.add('hidden'); }
    }
    var btn = $('btnPack');
    if (btn) btn.disabled = S.busy || bad;
    var src = $('packSrc');
    if (src) src.textContent = S.kind === 'dir' ? (cnt ? t('packSrcSel', { n: cnt }) : t('packSrcCur', { p: S.path })) : t('packSrcCur', { p: S.path || '' });
    var chips = $('packChips');
    if (chips) {
      if (fmt.indexOf('faw4') === 0) {
        var list = [];
        list.push(chip(fmt === 'faw4-zstd' ? t('chipZstd') : (fmt === 'faw4-lzma2' ? t('chipLzma') : t('chipAuto')), 'chip-codec'));
        list.push($('packPassword').value ? chip(t('chipEnc'), 'chip-enc') : chip(t('chipNoEnc'), 'chip-muted'));
        var rec = parseInt($('packRecovery').value, 10) || 0;
        list.push(rec > 0 ? chip(t('chipRec', { n: rec }), 'chip-rec') : chip(t('chipNoRec'), 'chip-muted'));
        var vol = parseInt($('packVolume').value, 10) || 0;
        list.push(vol > 0 ? chip(t('chipVol', { n: vol }), 'chip-vol') : chip(t('chipNoVol'), 'chip-muted'));
        chips.innerHTML = list.join('');
      } else if (fmt === 'faw5') {
        var list5 = [];
        list5.push(chip(t('chipDedup'), 'chip-codec'));
        list5.push($('packPassword').value ? chip(t('chipEnc'), 'chip-enc') : chip(t('chipNoEnc'), 'chip-muted'));
        chips.innerHTML = list5.join('');
      } else chips.innerHTML = '';
    }
    updatePwMeter();
  }
  function refreshPackUI() { if (S.kind === 'dir' || S.kind === 'file') renderPackExtras(packCount()); }
  function renderArchiveExtras(locked) {
    var chips = $('archiveChips');
    if (!chips) return;
    var meta = S.archiveMeta || {};
    var list = [];
    var fmt = meta.format || (S.av && S.av.container_format) || extOf(S.path).replace('.', '').toUpperCase();
    if (fmt) list.push(chip(String(fmt).toUpperCase(), 'chip-codec'));
    if (meta.codec) list.push(chip(t('chipCodecVal', { c: meta.codec }), 'chip-codec'));
    if (!locked && S.entries.length) {
      var files = 0;
      for (var i = 0; i < S.entries.length; i++) if (!S.entries[i].dir) files++;
      list.push(chip(t('archEntries', { n: files }), ''));
    }
    if (S.av && S.av.archive_size != null) list.push(chip(t('archSize', { s: fmtBytes(S.av.archive_size, true) }), ''));
    if (S.encrypted || meta.encrypted) list.push(chip(t('archEncrypted'), 'chip-enc'));
    if (meta.recovery > 0) list.push(chip(t('chipRec', { n: meta.recovery }), 'chip-rec'));
    if (meta.volume_mb > 0) list.push(chip(t('chipVol', { n: meta.volume_mb }), 'chip-vol'));
    if (locked) list.push(chip(t('chipLocked'), 'chip-warn'));
    chips.innerHTML = list.join('');
  }

  function renderActions() {
    var act = $('actions'), pack = $('packPanel'), unpack = $('unpackPanel'), lock = $('lockHint');
    pack.classList.add('hidden'); unpack.classList.add('hidden'); lock.classList.add('hidden'); lock.classList.remove('locked');
    var up = $('btnUp'); if (up) up.disabled = S.kind === '';
    var rf = $('btnRefresh'); if (rf) rf.disabled = !S.path || S.busy;
    if (S.kind === 'dir' || S.kind === 'file') {
      act.classList.remove('hidden');
      pack.classList.remove('hidden');
      if (!S.outTouched || !$('packOut').value) $('packOut').value = defaultOutput();
      var cnt = packCount();
      $('btnPack').textContent = cnt > 0 ? t('pack') + ' (' + cnt + ')' : t('pack');
      renderPackExtras(cnt);
      return;
    }
    if (S.kind === 'archive') {
      act.classList.remove('hidden');
      unpack.classList.remove('hidden');
      var locked = isLockedCode();
      var permitted = !!(S.av && S.av.permitted);
      if (!permitted || locked) {
        lock.classList.remove('hidden');
        lock.classList.toggle('locked', locked);
        lock.textContent = locked ? t('lockHintPass') : t('lockHint');
      }
      if (!S.unpackInit || !$('unpackDest').value) $('unpackDest').value = suggestUnpackName();
      var choices = selectedChoices(sortedRows());
      var bs = $('btnUnpackSel');
      var showSel = choices.length > 0 && permitted && !locked;
      bs.classList.toggle('hidden', !showSel);
      bs.textContent = t('unpackSel') + (choices.length ? ' (' + choices.length + ')' : '');
      bs.disabled = !permitted || locked;
      $('btnUnpack').disabled = !permitted || locked;
      var editBtn = $('btnEditArchive');
      if (editBtn) {
        var canEdit = isFaw5Archive() && permitted && !locked;
        editBtn.classList.toggle('hidden', !canEdit);
        editBtn.disabled = !canEdit || S.busy;
      }
      renderArchiveExtras(locked);
      return;
    }
    act.classList.add('hidden');
  }

  function selectedChoices(rows) {
    var out = [];
    for (var i = 0; i < rows.length; i++) if (S.sel.has(rows[i].key)) out.push({ name: rows[i].name, directory: !!rows[i].dir });
    return out;
  }

  function isWeakPC() {
    return !!(S.settings && S.settings.weak_pc);
}

function applyWeakUI() {
    document.documentElement.classList.toggle('weak-pc', isWeakPC());
}

function weakText(ru, en) {
    return S.lang === 'EN' ? en : ru;
}

function postWeakChoice(enable) {
    var payload = {
        language: (S.settings && S.settings.language) || S.lang || 'RU',
        cpu: settingCpu(S.settings || {}),
        memory_mib: settingMem(S.settings || {}),
        weak_pc: !!enable,
        weak_pc_prompted: true
    };
    api('/api/settings', payload).then(function (j) {
        S.settings = j.settings || payload;
        S.lang = (j.settings && j.settings.language) || payload.language;
        renderAll();
        toast(enable ? weakText('Режим слабого ПК включён', 'Weak PC mode enabled') : weakText('Можно включить позже в настройках', 'You can enable it later in settings'), 'ok');
    }).catch(function (e) {
        toast(apiErr(e), 'err');
    });
}

function showWeakOffer() {
    var body = '<div class="weak-offer">' +
        '<p>' + esc(weakText('Обнаружен слабый компьютер: мало ядер CPU или ОЗУ (2 ГБ и меньше).', 'A low-end computer was detected: few CPU cores or 2 GB RAM or less.')) + '</p>' +
        '<div class="hint-box">' + esc(weakText('Режим слабого ПК убирает сложные SVG-иконки и анимации, отключает тени и размытие, снижает бюджеты CPU и памяти. Функции архиватора и проверка CustomAV работают как обычно.', 'Weak PC mode removes complex SVG icons and animations, disables shadows and blur, and lowers CPU/memory budgets. Archive features and CustomAV checks keep working.')) + '</div>' +
        '</div>';
    openModal(weakText('Режим слабого ПК', 'Weak PC mode'), body, [
        { label: weakText('Не сейчас', 'Not now'), cls: 'ghost', id: 'weakNo', act: function () { closeModal(); postWeakChoice(false); } },
        { label: weakText('Включить', 'Enable'), cls: 'primary', id: 'weakYes', act: function () { closeModal(); postWeakChoice(true); } }
    ], false, { opener: null, onDismiss: function () { closeModal(); postWeakChoice(false); } });
}

function renderAll() {
    applyWeakUI();
    applyI18n();
    refreshPwUI();
    $('pathInput').value = S.path || '';
    var fi = $('filterInput');
    if (fi) fi.value = S.filter || '';
    var fc = $('filterClear');
    if (fc) fc.classList.toggle('hidden', !String(S.filter || '').length);
    renderStatus();
    renderCrumbs();
    renderTable();
    renderActions();
    renderActivity();
  }

  function resetView() {
    S.sel = new Set();
    S.password = '';
    S.prefix = '';
    S.entriesCode = '';
    S.encrypted = false;
    S.archiveMeta = null;
    S.entriesError = '';
    S.outTouched = false;
    S.unpackInit = false;
    S.filter = '';
    S.rowLimit = ROW_STEP;
    S.av = null;
    S.fileInfo = null;
    rowsCache = null;
    var fi = $('filterInput'); if (fi) fi.value = '';
    var fc = $('filterClear'); if (fc) fc.classList.add('hidden');
    var po = $('packOut'); if (po) po.value = '';
    var ud = $('unpackDest'); if (ud) ud.value = '';
    setPwValue('unpackPassword', '');
    clearListAlert();
  }
  function applyOpen(j, entriesCode, enc) {
    resetView();
    S.path = j.path || S.path || '';
    if (j.kind === 'dir') {
      S.kind = 'dir'; S.listing = j.listing || { path: S.path, entries: [] }; S.entries = []; S.av = null;
    } else if (j.kind === 'archive') {
      S.kind = 'archive'; S.listing = null; S.entries = j.entries || []; S.av = j.av || null;
      S.entriesError = j.entries_error || '';
      S.entriesCode = entriesCode || j.entries_code || '';
      S.encrypted = !!enc || !!(j.meta && j.meta.encrypted);
      S.archiveMeta = (j.meta && typeof j.meta === 'object') ? j.meta : null;
    } else if (j.kind === 'file') {
      S.kind = 'file'; S.listing = null; S.entries = []; S.av = null; S.fileInfo = j;
    } else {
      S.kind = ''; S.listing = null; S.entries = []; S.av = null;
    }
    rowsCache = null;
    renderAll();
  }

  function openDir(path) {
    if (S.busy) return;
    mgrClearPendingUnpack();
    var run = startRun({ title: t('loading'), detail: path, input: path, cancel: false, kind: 'browse' });
    api('/api/fs?path=' + encodeURIComponent(path)).then(function (j) {
      if (!isCurrentRun(run)) return;
      endRun(run, 'done');
      run.applied = true;
      applyOpen({ kind: 'dir', path: (j.listing && j.listing.path) || path, listing: j.listing }, '', false);
    }).catch(function (e) {
      if (!isCurrentRun(run)) { if (run.applied && !isAbort(e)) toast(apiErr(e), 'err'); return; }
      endRun(run, 'failed');
      if (isAbort(e)) return;
      var msg = t('errOpen') + ': ' + apiErr(e);
      showListAlert(msg);
      toast(msg, 'err');
    });
  }
  function openPath(path, password) {
    if (S.busy) return;
    path = String(path == null ? '' : path).trim();
    if (!path) { toast(t('errEmpty'), 'err'); return; }
    var run = startRun({ title: t('reading'), detail: path, input: path, cancel: true, progress: true, kind: 'open' });
    api('/api/open', { path: path, password: password || '' }, { signal: run.signal, headers: { 'X-Fawusk-Operation': run.operationID } }).then(function (j) {
      if (!isCurrentRun(run)) return;
      var openFailed = j.kind === 'archive' && !!j.entries_error;
      endRun(run, openFailed ? 'failed' : 'done');
      run.applied = true;
      var code = j.kind === 'archive' ? (j.entries_code || '') : '';
      var realPath = j.kind === 'archive' ? (j.path || path) : path;
      if (j.kind === 'archive') {
        if (password && !code) mgrSetPassword(realPath, password);
        else if (password) mgrClearPassword(realPath);
        mgrTouch(realPath);
      }
      if (j.kind === 'archive' && code === 'password_required' && !password) {
        applyOpen(j, code, true);
        unlockArchive(path, { opener: $('btnUnlock') || null });
        return;
      }
      if (j.kind === 'archive' && code === 'wrong_password') {
        applyOpen(j, code, true);
        toast(t('wrongPass'), 'err');
        return;
      }
      applyOpen(j, code, j.kind === 'archive' && (code === 'password_required' || code === 'wrong_password'));
      if (j.kind === 'archive' && password && !code) S.password = password;
      if (j.kind === 'archive') mgrAfterOpen(realPath);
      else mgrClearPendingUnpack();
    }).catch(function (e) {
      mgrClearPendingUnpack(path);
      if (!isCurrentRun(run)) { if (run.applied && !isAbort(e)) toast(apiErr(e), 'err'); return; }
      endRun(run, isAbort(e) ? 'cancelled' : 'failed');
      if (isAbort(e)) return;
      var msg = t('errOpen') + ': ' + apiErr(e);
      showListAlert(msg);
      toast(msg, 'err');
    });
  }
  function refreshView() {
    if (S.busy) return;
    if (!S.path) { toast(t('errEmpty'), 'err'); return; }
    if (S.kind === 'dir') openDir(S.path);
    else if (S.kind === 'archive') openPath(S.path);
    else openPath(S.path);
  }
  function setArchivePrefix(p) {
    S.prefix = p || '';
    S.sel = new Set();
    S.filter = '';
    S.rowLimit = ROW_STEP;
    rowsCache = null;
    var fi = $('filterInput'); if (fi) fi.value = '';
    var fc = $('filterClear'); if (fc) fc.classList.add('hidden');
    renderAll();
  }
  function goUp() {
    if (S.busy) return;
    if (S.kind === 'dir' && S.listing) { if (S.listing.parent) openDir(S.listing.parent); return; }
    if (S.kind === 'archive') {
      if (S.prefix) {
        var p = S.prefix.replace(/\/$/, '');
        var i = p.lastIndexOf('/');
        setArchivePrefix(i < 0 ? '' : p.slice(0, i + 1));
      } else openDir(dirname(S.path));
      return;
    }
    if (S.path) openDir(dirname(S.path));
  }

  /* ---------------- Report ---------------- */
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
  function showReport(extraError, opener) {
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
    html += '<div class="rep-scroll"><table class="rep-tbl"><thead><tr><th>' + esc(t('fileCol')) + '</th><th>' + esc(t('sizeCol')) + '</th><th>' + esc(t('stateCol')) + '</th><th>' + esc(t('coverCol')) + '</th></tr></thead><tbody>';
    for (var k = 0; k < Math.min(files.length, 300); k++) {
      var fl = files[k];
      var cov = fl.coverage ? (fl.coverage.status + (fl.coverage.skipped_type ? ' (' + fl.coverage.skipped_type + ')' : '')) : '';
      var note = fileAnalysisNote(fl.analysis);
      html += '<tr><td class="mono">' + esc(fl.path) + (note ? '<div class="note" style="margin-top:2px">' + esc(note) + '</div>' : '') + '</td><td>' + esc(fmtBytes(fl.size, true)) + '</td><td><span class="pill ' + esc(fl.state) + '">' + esc(stateLabel(fl.state)) + '</span></td><td>' + esc(cov) + '</td></tr>';
    }
    html += '</tbody></table></div>';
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
    ], true, { opener: opener || null });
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
  function focusableIn(root) {
    var sel = 'a[href],button:not([disabled]),input:not([disabled]),select:not([disabled]),textarea:not([disabled]),[tabindex]:not([tabindex="-1"])';
    var all = root.querySelectorAll(sel);
    var out = [];
    for (var i = 0; i < all.length; i++) {
      var el = all[i];
      if (el.offsetWidth > 0 || el.offsetHeight > 0 || el.getClientRects().length > 0) out.push(el);
    }
    return out;
  }
  function openModal(title, bodyHTML, actions, wide, opts) {
    opts = opts || {};
    stopUpdatePoll();
    updView = null;
    mgrOpen = false;
    var modal = $('modal');
    if (modal.classList.contains('hidden')) lastFocus = opts.opener || document.activeElement;
    modalSerial++;
    $('modalTitle').textContent = title;
    var body = $('modalBody');
    body.innerHTML = bodyHTML;
    body.scrollTop = 0;
    var card = modal.querySelector('.modal-card');
    card.classList.toggle('wide', wide === true || wide === 'wide' || opts.size === 'wide' || !!opts.wide);
    card.classList.toggle('narrow', wide === 'narrow' || opts.size === 'narrow');
    card.classList.toggle('modal-sm', wide === 'narrow' || opts.size === 'narrow');
    var foot = $('modalFoot');
    foot.innerHTML = '';
    (actions || []).forEach(function (a) {
      var b = document.createElement('button');
      b.type = 'button';
      b.className = 'btn ' + (a.cls || 'ghost');
      b.textContent = a.label;
      if (a.id) b.id = a.id;
      if (a.title) b.title = a.title;
      b.addEventListener('click', function () { a.act(); });
      foot.appendChild(b);
    });
    modalDismiss = typeof opts.onDismiss === 'function' ? opts.onDismiss : null;
    modal.classList.remove('hidden');
    document.body.classList.add('modal-open');
    var target = null;
    if (opts.initial) { try { target = modal.querySelector(opts.initial); } catch (e) { target = null; } }
    if (!target) target = modal.querySelector('[data-autofocus]');
    if (!target) target = card;
    if (target && target.focus) { try { target.focus(); } catch (e2) {} }
    return modalSerial;
  }
  function closeModal() {
    stopUpdatePoll();
    updView = null;
    var modal = $('modal');
    if (!modal || modal.classList.contains('hidden')) return;
    mgrOpen = false;
    mgrRenamePath = '';
    mgrCloseMenu(false);
    modalSerial++;
    modal.classList.add('hidden');
    $('modalBody').innerHTML = '';
    $('modalFoot').innerHTML = '';
    modalDismiss = null;
    document.body.classList.remove('modal-open');
    var lf = lastFocus;
    lastFocus = null;
    if (lf && lf.focus && document.body.contains(lf) && !lf.disabled) { try { lf.focus({ preventScroll: true }); } catch (e) { try { lf.focus(); } catch (e2) {} } }
    setTimeout(maybeShowQueuedUpdate, 40);
  }
  function dismissModal() {
    if (S.busy) return;
    if (modalDismiss) { var fn = modalDismiss; fn(); return; }
    closeModal();
  }
  function maybeShowQueuedUpdate() {
    if (!queuedUpdate) return;
    var modal = $('modal');
    if (!modal || !modal.classList.contains('hidden') || S.busy) return;
    var q = queuedUpdate;
    queuedUpdate = null;
    showUpdatePrompt(q.label, q.url, !!q.canInstall);
  }

  /* ---------------- Password prompt (async verify, retry, cancel) ---------------- */
  function askPassword(o) {
    return new Promise(function (resolve) {
      var settled = false, pending = false, ctrl = null, seq = 0;
      function finish(val) { if (settled) return; settled = true; resolve(val); }
      var body = '<div class="pw-modal">' +
        (o.hint ? '<p class="pw-modal-hint">' + esc(o.hint) + '</p>' : '') +
        '<label class="pw-modal-label" for="askPass">' + esc(t('password')) + '</label>' +
        '<div class="pw-wrap" id="askWrap">' +
          '<input id="askPass" class="inp pw-inp" type="password" autocomplete="off" maxlength="1024" spellcheck="false" placeholder="' + esc(t('passOptPh')) + '" aria-describedby="askErr">' +
          '<button type="button" class="pw-btn" data-pw-eye="askPass" aria-label="' + esc(t('showPass')) + '" title="' + esc(t('showPass')) + '" aria-pressed="false"><svg class="ico" aria-hidden="true"><use href="#i-eye"/></svg></button>' +
          '<button type="button" class="pw-btn hidden" data-pw-clear="askPass" aria-label="' + esc(t('clearField')) + '" title="' + esc(t('clearField')) + '"><svg class="ico" aria-hidden="true"><use href="#i-x"/></svg></button>' +
        '</div>' +
        '<div id="askErr" class="pw-err hidden" role="alert"></div>' +
        '<div class="pw-modal-note">' + esc(t('passNoteShort')) + '</div>' +
      '</div>';
      function showErr(msg) {
        var el = $('askErr');
        if (!el) return;
        el.textContent = msg || '';
        el.classList.toggle('hidden', !msg);
        var wrap = $('askWrap');
        if (wrap && msg) { wrap.classList.remove('shake'); void wrap.offsetWidth; wrap.classList.add('shake'); }
      }
      function setPending(on) {
        pending = on;
        var inp = $('askPass'), go = $('askGo');
        if (inp) inp.readOnly = on;
        if (go) { go.disabled = on; go.textContent = on ? t('checking') : (o.confirmLabel || t('continueBtn')); }
        var eye = document.querySelector('[data-pw-eye="askPass"]'); if (eye) eye.disabled = on;
        var clr = document.querySelector('[data-pw-clear="askPass"]'); if (clr) clr.disabled = on;
      }
      function dismiss() {
        if (settled) return;
        if (pending && ctrl) { try { ctrl.abort(); } catch (e) {} pending = false; }
        closeModal();
        finish(null);
      }
      function cancel() {
        if (pending) { dismiss(); return; }
        closeModal();
        finish(null);
      }
      function submit() {
        if (pending || settled) return;
        var inp = $('askPass');
        if (!inp) return;
        var pw = inp.value;
        if (!pw) { showErr(t('passNeeded')); inp.focus(); return; }
        showErr('');
        setPending(true);
        ctrl = (typeof AbortController !== 'undefined') ? new AbortController() : null;
        var mySeq = seq;
        Promise.resolve().then(function () {
          return o.verify(pw, ctrl ? ctrl.signal : undefined);
        }).then(function (res) {
          if (settled || seq !== mySeq) return;
          pending = false;
          setPending(false);
          if (res && res.ok) {
            ctrl = null;
            closeModal();
            finish({ password: pw, value: res.value, extra: res.extra || null });
          } else {
            ctrl = null;
            showErr((res && res.error) || t('wrongPass'));
            var i2 = $('askPass');
            if (i2) { i2.focus(); try { i2.select(); } catch (e) {} }
          }
        }).catch(function (e) {
          if (settled || seq !== mySeq) return;
          pending = false;
          setPending(false);
          ctrl = null;
          if (isAbort(e)) return;
          showErr(apiErr(e));
        });
      }
      seq = openModal(o.title, body, [
        { label: t('cancel'), cls: 'ghost', id: 'pwCancel', act: cancel },
        { label: o.confirmLabel || t('continueBtn'), cls: 'primary', id: 'askGo', act: submit }
      ], 'narrow', { initial: '#askPass', opener: o.opener || null, onDismiss: dismiss });
      setupPwField('askPass', function () { var err = $('askErr'); if (err && !err.classList.contains('hidden')) err.classList.add('hidden'); });
      var inp = $('askPass');
      if (inp) inp.addEventListener('keydown', function (e) {
        if (e.key === 'Enter') { e.preventDefault(); submit(); }
        else if (e.key === 'Escape') { e.preventDefault(); e.stopPropagation(); dismiss(); }
      });
    });
  }
  function unlockArchive(path, opts) {
    opts = opts || {};
    return askPassword({
      title: t('passTitle'),
      hint: t('passModalHint', { name: basename(path) }),
      confirmLabel: t('unlock'),
      opener: opts.opener || document.activeElement,
      verify: function (pw, signal) {
        return api('/api/open', { path: path, password: pw }, { signal: signal }).then(function (j) {
          if (j.kind === 'archive') {
            var code = j.entries_code || '';
            if (code === 'password_required' || code === 'wrong_password') return { ok: false, error: t('wrongPass') };
          }
          return { ok: true, value: j };
        }).catch(function (e) {
          if (isAbort(e)) throw e;
          return { ok: false, error: apiErr(e) };
        });
      }
    }).then(function (res) {
      if (!res) { mgrClearPendingUnpack(path); return; }
      applyOpen(res.value, '', true);
      S.password = res.password || '';
      setPwValue('unpackPassword', res.password || '');
      var real = (res.value && res.value.path) || path;
      mgrSetPassword(real, res.password || '');
      mgrTouch(real);
      toast(t('unlocked'), 'ok');
      mgrAfterOpen(real);
      var ae = document.activeElement;
      if (!ae || ae === document.body || ae.offsetParent === null) focusTable();
    }).catch(function (e) {
      if (!isAbort(e)) toast(apiErr(e), 'err');
    });
  }
  function promptUnpackPassword(selected, dest, stat) {
    var t0 = 0;
    askPassword({
      title: t('passTitle'),
      hint: t('passModalHintUnpack', { name: basename(S.path) }),
      confirmLabel: t('continueBtn'),
      opener: $('unpackPassword') || $('btnUnpack') || null,
      verify: function (pw, signal) {
        t0 = Date.now();
        var body = { path: S.path, dest: dest, password: pw };
        if (selected && selected.length) body.selected = selected;
        return api('/api/unpack', body, { signal: signal }).then(function (j) {
          if (!j.ok && (j.code === 'wrong_password' || j.code === 'password_required')) return { ok: false, error: t('wrongPass') };
          return { ok: true, value: j, extra: Date.now() - t0 };
        }).catch(function (e) {
          if (isAbort(e)) throw e;
          return { ok: false, error: apiErr(e) };
        });
      }
    }).then(function (res) {
      if (!res) return;
      if (res.password && S.path) mgrSetPassword(S.path, res.password);
      finishUnpack(res.value, selected, dest, stat, res.extra || 0, res.password);
    }).catch(function (e) {
      if (!isAbort(e)) toast(apiErr(e), 'err');
    });
  }

  /* ---------------- FAW 5 archive editor ---------------- */
  function updKindLabel(kind) {
    return t(kind === 'add' ? 'updKindAdd' : kind === 'replace' ? 'updKindReplace' : kind === 'delete' ? 'updKindDelete' : 'updKindRename');
  }
  function updPlanSummary(c) {
    if (c.kind === 'add') return (c.path || basename(c.source)) + ' ← ' + c.source;
    if (c.kind === 'replace') return c.path + ' ← ' + c.source;
    if (c.kind === 'delete') return c.path;
    return c.path + ' → ' + c.new_name;
  }
  function updSetPlanError(msg) {
    var el = $('updPlanErr');
    if (!el) return;
    el.textContent = msg || '';
    el.classList.toggle('hidden', !msg);
  }
  function updSelectedEntry() {
    if (!updEd || !updEd.selected) return null;
    for (var i = 0; i < updEd.entries.length; i++) if (updEd.entries[i].name === updEd.selected) return updEd.entries[i];
    return null;
  }
  function updSyncEditorButtons() {
    var has = !!(updEd && updEd.selected);
    var d = $('updDelete'), r = $('updRename'), p = $('updReplace');
    if (d) d.disabled = !has;
    if (r) r.disabled = !has;
    if (p) p.disabled = !has;
  }
  function renderUpdEditorPlan() {
    var list = $('updPlan');
    if (!list || !updEd) return;
    var changes = updEd.changes || [], html = '';
    if (!changes.length) {
      html = '<li class="upd-plan-empty">' + esc(t('updPlannedEmpty')) + '</li>';
    } else {
      for (var i = 0; i < changes.length; i++) {
        var c = changes[i];
        html += '<li class="upd-plan-item upd-plan-' + esc(c.kind) + '">' +
          '<span class="upd-plan-kind">' + esc(updKindLabel(c.kind)) + '</span>' +
          '<span class="upd-plan-text mono">' + esc(updPlanSummary(c)) + '</span>' +
          '<button type="button" class="icon-x sm upd-plan-remove" data-upd-remove="' + i + '" aria-label="' + esc(t('updDrop')) + '" title="' + esc(t('updDrop')) + '"><span aria-hidden="true">&times;</span></button>' +
        '</li>';
      }
    }
    list.innerHTML = html;
    var n = changes.length;
    var cnt = $('updPlanCount');
    if (cnt) cnt.textContent = n ? '(' + n + ')' : '';
    var apply = $('updApply');
    if (apply) {
      apply.disabled = !n;
      apply.textContent = n ? t('updApplyN', { n: n }) : t('updApply');
    }
    updSyncEditorButtons();
  }
  function updSelectEntry(name) {
    if (!updEd) return;
    updEd.selected = name || '';
    var rows = document.querySelectorAll('#updEntries [data-upd-entry]');
    for (var i = 0; i < rows.length; i++) {
      var on = rows[i].getAttribute('data-upd-entry') === updEd.selected;
      rows[i].classList.toggle('sel', on);
      rows[i].setAttribute('aria-selected', on ? 'true' : 'false');
    }
    var rn = $('updRenameTo');
    if (rn) rn.value = updEd.selected;
    updSetPlanError('');
    updSyncEditorButtons();
  }
  function updEditorDismiss() {
    updEd = null;
    closeModal();
  }
  function showArchiveEditor(opener) {
    if (S.busy) return;
    if (S.kind !== 'archive' || !S.path || isLockedCode()) return;
    if (!isFaw5Archive()) { toast(t('updFailed'), 'err'); return; }
    var entries = (S.entries || []).slice().sort(function (a, b) {
      if (!!a.dir !== !!b.dir) return a.dir ? -1 : 1;
      var an = String(a.name).toLowerCase(), bn = String(b.name).toLowerCase();
      return an < bn ? -1 : (an > bn ? 1 : 0);
    });
    updEd = { path: S.path, entries: entries, changes: [], selected: '' };
    var pw = mgrGetPassword(S.path) || S.password || ($('unpackPassword') ? $('unpackPassword').value : '') || '';
    var entriesHTML = '';
    if (!entries.length) {
      entriesHTML = '<div class="upd-entries-empty">' + esc(t('updNoEntries')) + '</div>';
    } else {
      for (var i = 0; i < entries.length; i++) {
        var en = entries[i];
        entriesHTML += '<button type="button" class="upd-entry' + (en.dir ? ' is-dir' : '') + '" role="option" aria-selected="false" data-upd-entry="' + esc(en.name) + '">' +
          iconHTML(en.dir ? 'folder' : (en.kind || 'file')) +
          '<span class="upd-entry-name">' + esc(en.name) + '</span>' +
          '<span class="upd-entry-meta">' + (en.dir ? '' : esc(fmtBytes(en.size, en.size_known))) + '</span>' +
        '</button>';
      }
    }
    var body = '<div class="upd-ed">' +
      '<div class="upd-lead">' + esc(t('updEditorLead', { name: basename(S.path) })) + '</div>' +
      '<div class="upd-grid">' +
        '<div class="upd-col">' +
          '<div class="upd-sec-title">' + esc(t('updArchiveContents')) + '</div>' +
          '<div class="upd-entries" id="updEntries" role="listbox" aria-label="' + esc(t('updArchiveContents')) + '">' + entriesHTML + '</div>' +
          '<div class="upd-hint">' + esc(t('updSelectHint')) + '</div>' +
          '<div class="upd-actions">' +
            '<button type="button" class="btn danger sm" id="updDelete">' + esc(t('updDelete')) + '</button>' +
          '</div>' +
          '<div class="upd-row">' +
            '<div class="field grow"><label for="updRenameTo">' + esc(t('updNewPath')) + '</label><input id="updRenameTo" class="inp" type="text" autocomplete="off" spellcheck="false" placeholder="' + esc(t('updNewPath')) + '"></div>' +
            '<button type="button" class="btn ghost" id="updRename">' + esc(t('updRenameBtn')) + '</button>' +
          '</div>' +
          '<div class="upd-row">' +
            '<div class="field grow"><label for="updReplaceSrc">' + esc(t('updReplaceSource')) + '</label><input id="updReplaceSrc" class="inp" type="text" autocomplete="off" spellcheck="false" placeholder="/path/to/file"></div>' +
            '<button type="button" class="btn ghost" id="updReplace">' + esc(t('updReplaceBtn')) + '</button>' +
          '</div>' +
        '</div>' +
        '<div class="upd-col">' +
          '<div class="upd-sec-title">' + esc(t('updAddTitle')) + '</div>' +
          '<div class="field"><label for="updAddSrc">' + esc(t('updSourceDisk')) + '</label><input id="updAddSrc" class="inp" type="text" autocomplete="off" spellcheck="false" placeholder="/path/to/file-or-folder"></div>' +
          '<div class="field"><label for="updAddPath">' + esc(t('updArchivePath')) + '</label><input id="updAddPath" class="inp" type="text" autocomplete="off" spellcheck="false" placeholder="dir/file.txt"></div>' +
          '<div class="upd-actions"><button type="button" class="btn ghost sm" id="updAdd">' + esc(t('updAddBtn')) + '</button></div>' +
          '<div class="upd-opts">' +
            '<div class="field"><label for="updCodec">' + esc(t('updCodec')) + '</label><select id="updCodec" class="sel"><option value="">' + esc(t('updCodecKeep')) + '</option><option value="auto">auto</option><option value="fe1">fe1</option><option value="zstd">zstd</option><option value="store">store</option></select></div>' +
            '<div class="field"><label for="updLevel">' + esc(t('updLevel')) + '</label><select id="updLevel" class="sel"><option value="0" selected>' + esc(t('updLevelKeep')) + '</option><option value="1">' + esc(t('lvlFast')) + '</option><option value="6">' + esc(t('lvlGood')) + '</option><option value="9">' + esc(t('lvlMax')) + '</option></select></div>' +
          '</div>' +
          '<div class="field"><label for="updPassword">' + esc(t('password')) + '</label><input id="updPassword" class="inp pw-inp" type="password" autocomplete="off" maxlength="1024" spellcheck="false" placeholder="' + esc(t('passOptPh')) + '" value="' + esc(pw) + '"></div>' +
          '<div class="upd-note">' + esc(t('updPasswordNote')) + '</div>' +
        '</div>' +
      '</div>' +
      '<div class="upd-sec-title">' + esc(t('updPlanned')) + ' <span id="updPlanCount" class="upd-count"></span></div>' +
      '<div id="updPlanErr" class="field-hint bad hidden" role="alert"></div>' +
      '<ul id="updPlan" class="upd-plan" aria-live="polite"></ul>' +
    '</div>';
    openModal(t('editArchiveTitle'), body, [
      { label: t('cancel'), cls: 'ghost', id: 'updCancel', act: updEditorDismiss },
      { label: t('updApply'), cls: 'primary', id: 'updApply', act: applyArchiveEditor }
    ], true, { initial: '#updEntries', opener: opener || $('btnEditArchive') || null, onDismiss: updEditorDismiss });
    var eb = $('updEntries');
    if (eb) eb.addEventListener('click', function (e) {
      var b = e.target && e.target.closest ? e.target.closest('[data-upd-entry]') : null;
      if (b && updEd) updSelectEntry(b.getAttribute('data-upd-entry'));
    });
    var delBtn = $('updDelete');
    if (delBtn) delBtn.addEventListener('click', function () {
      if (!updEd) return;
      if (!updEd.selected) { updSetPlanError(t('updNoSelection')); return; }
      updEd.changes.push({ kind: 'delete', path: updEd.selected, source: '', new_name: '' });
      updSetPlanError('');
      renderUpdEditorPlan();
    });
    var renBtn = $('updRename');
    if (renBtn) renBtn.addEventListener('click', function () {
      if (!updEd) return;
      if (!updEd.selected) { updSetPlanError(t('updNoSelection')); return; }
      var nn = String($('updRenameTo') ? $('updRenameTo').value : '').trim();
      if (!nn) { updSetPlanError(t('updNeedNewName')); return; }
      if (nn === updEd.selected) { updSetPlanError(t('updSameName')); return; }
      updEd.changes.push({ kind: 'rename', path: updEd.selected, source: '', new_name: nn });
      updSetPlanError('');
      renderUpdEditorPlan();
    });
    var repBtn = $('updReplace');
    if (repBtn) repBtn.addEventListener('click', function () {
      if (!updEd) return;
      if (!updEd.selected) { updSetPlanError(t('updNoSelection')); return; }
      var src = String($('updReplaceSrc') ? $('updReplaceSrc').value : '').trim();
      if (!src) { updSetPlanError(t('updNeedSource')); return; }
      var en = updSelectedEntry();
      if (en && en.dir) { updSetPlanError(t('updReplaceDir')); return; }
      updEd.changes.push({ kind: 'replace', path: updEd.selected, source: src, new_name: '' });
      updSetPlanError('');
      renderUpdEditorPlan();
    });
    var addBtn = $('updAdd');
    if (addBtn) addBtn.addEventListener('click', function () {
      if (!updEd) return;
      var src = String($('updAddSrc') ? $('updAddSrc').value : '').trim();
      if (!src) { updSetPlanError(t('updNeedSource')); return; }
      var p = String($('updAddPath') ? $('updAddPath').value : '').trim();
      updEd.changes.push({ kind: 'add', path: p, source: src, new_name: '' });
      updSetPlanError('');
      renderUpdEditorPlan();
    });
    var plan = $('updPlan');
    if (plan) plan.addEventListener('click', function (e) {
      var b = e.target && e.target.closest ? e.target.closest('[data-upd-remove]') : null;
      if (!b || !updEd) return;
      var idx = parseInt(b.getAttribute('data-upd-remove'), 10);
      if (!isFinite(idx) || idx < 0 || idx >= updEd.changes.length) return;
      updEd.changes.splice(idx, 1);
      updSetPlanError('');
      renderUpdEditorPlan();
    });
    renderUpdEditorPlan();
  }
  function applyArchiveEditor() {
    if (S.busy || !updEd) return;
    if (!updEd.changes.length) { updSetPlanError(t('updEmpty')); return; }
    var pw = $('updPassword') ? $('updPassword').value : '';
    if (pw.length > 1024) { updSetPlanError(t('passTooLong')); return; }
    var codec = $('updCodec') ? $('updCodec').value : '';
    var level = parseInt($('updLevel') ? $('updLevel').value : '0', 10) || 0;
    var archivePath = updEd.path;
    var changes = updEd.changes.map(function (c) {
      return { kind: c.kind, path: c.path || '', source: c.source || '', new_name: c.new_name || '' };
    });
    updSetPlanError('');
    var run = startRun({ title: t('updRunning'), detail: basename(archivePath), safeName: basename(archivePath), input: archivePath, output: archivePath, cancel: true, progress: true, kind: 'update' });
    api('/api/update', { path: archivePath, password: pw, changes: changes, codec: codec, level: level }, { signal: run.signal, headers: { 'X-Fawusk-Operation': run.operationID } }).then(function (j) {
      if (!isCurrentRun(run)) return;
      if (j && j.ok) {
        endRun(run, 'done');
        run.applied = true;
        var f = j.faw5 || {};
        if (pw) { mgrSetPassword(j.path || archivePath, pw); S.password = pw; }
        var okMsg = (f.reused !== undefined) ? t('updDoneStats', { reused: f.reused, created: f.new, removed: f.removed }) : t('updDone');
        toast(okMsg, 'ok');
        updEd = null;
        closeModal();
        openPath(j.path || archivePath, pw || undefined);
        return;
      }
      endRun(run, 'failed');
      run.applied = true;
      var code = (j && j.code) || '';
      var msg = code === 'wrong_password' || code === 'password_required' ? t('wrongPass') : ((j && j.error) || t('updFailed'));
      if (updEd) updSetPlanError(msg);
      toast(msg, 'err');
    }).catch(function (e) {
      if (!isCurrentRun(run)) { if (run.applied && !isAbort(e)) toast(apiErr(e), 'err'); return; }
      endRun(run, isAbort(e) ? 'cancelled' : 'failed');
      run.applied = true;
      if (isAbort(e)) return;
      var msg = apiErr(e);
      if (updEd) updSetPlanError(msg);
      toast(msg, 'err');
    });
  }

  /* ---------------- File browser ---------------- */
  function openBrowser(opts) {
    opts = opts || {};
    if (S.busy) return;
    var mode = opts.mode || 'file';
    var isSave = mode === 'save';
    var start = opts.start || S.home || '/';
    var cur = { path: '', input: start, parent: '', entries: [], sel: null, error: '', filter: '', loading: true };
    var loadSeq = 0, mserial = 0, triedFallback = false, lastListScroll = 0;

    function alive() { return !!mserial && mserial === modalSerial && !$('modal').classList.contains('hidden'); }
    function filteredEntries() {
      var q = String(cur.filter || '').trim().toLowerCase();
      var out = [];
      for (var i = 0; i < cur.entries.length; i++) {
        var e = cur.entries[i];
        if (!q || e.name.toLowerCase().indexOf(q) >= 0) out.push({ e: e, i: i });
      }
      return out;
    }
    function renderFilterClear() {
      var fc = $('brFilterClear');
      if (fc) fc.classList.toggle('hidden', !String(cur.filter || '').length);
    }
    function updateChoose() {
      var b = $('brChoose');
      if (!b) return;
      if (mode === 'file') b.disabled = cur.loading || !cur.sel || !!cur.error;
      else b.disabled = cur.loading || !cur.path || !!cur.error;
    }
    function renderList() {
      var listEl = $('brList');
      if (!listEl) return;
      if (cur.loading) {
        listEl.innerHTML = '<div class="browser-loading"><span class="mini-spin" aria-hidden="true"></span><span>' + esc(t('loading')) + '</span></div>';
        updateChoose();
        return;
      }
      if (cur.error) {
        listEl.innerHTML = '<div class="browser-empty browser-error" role="alert">' + esc(t('errOpen')) + ': ' + esc(cur.error) + '</div>';
        updateChoose();
        return;
      }
      var list = '';
      if (cur.parent && !cur.filter) {
        list += '<div class="browser-item" role="option" aria-selected="false" tabindex="0" data-nav="' + esc(cur.parent) + '">' + iconHTML('folder') + '<span class="nm">.. ' + esc(t('upFolder')) + '</span></div>';
      }
      var vis = filteredEntries();
      for (var k = 0; k < vis.length; k++) {
        var e = vis[k].e, i = vis[k].i;
        var sel = (cur.sel === e.path);
        list += '<div class="browser-item' + (sel ? ' sel' : '') + '" role="option" aria-selected="' + (sel ? 'true' : 'false') + '" tabindex="0" data-i="' + i + '" data-dir="' + (e.dir ? '1' : '0') + '">' + iconHTML(e.kind || (e.dir ? 'folder' : 'file')) +
          '<span class="nm">' + esc(e.name) + '</span><span class="sz">' + (e.dir ? '' : esc(fmtBytes(e.size, e.size_known))) + '</span></div>';
      }
      if (!list) list = '<div class="browser-empty">' + esc(cur.filter ? t('brNoMatch') : t('emptyFolder')) + '</div>';
      listEl.innerHTML = list;
      listEl.scrollTop = lastListScroll;
      updateChoose();
      var selEl = listEl.querySelector('.browser-item.sel');
      if (selEl && selEl.scrollIntoView) { try { selEl.scrollIntoView({ block: 'nearest' }); } catch (e) {} }
    }
    function focusList() {
      var l = $('brList');
      if (!l) return;
      try { l.focus({ preventScroll: true }); } catch (e) { try { l.focus(); } catch (e2) {} }
    }
    function load(path, o) {
      o = o || {};
      var seq = ++loadSeq;
      var listEl = $('brList');
      if (o.rememberScroll && listEl) lastListScroll = listEl.scrollTop; else lastListScroll = 0;
      cur.loading = true;
      cur.sel = null;
      cur.error = '';
      cur.filter = '';
      var fi = $('brFilter'); if (fi) fi.value = '';
      renderFilterClear();
      renderList();
      var p = $('brPath'); if (p) p.value = path;
      return api('/api/fs?path=' + encodeURIComponent(path)).then(function (j) {
        if (seq !== loadSeq || !alive()) return;
        cur.loading = false;
        cur.path = j.listing.path;
        cur.input = j.listing.path;
        cur.parent = j.listing.parent || '';
        cur.entries = j.listing.entries || [];
        cur.sel = null;
        cur.error = '';
        cur.filter = '';
        var pi = $('brPath'); if (pi) pi.value = cur.path;
        var f = $('brFilter'); if (f) f.value = '';
        renderFilterClear();
        renderList();
        if (o.focusList) focusList();
      }).catch(function (e) {
        if (seq !== loadSeq || !alive()) return;
        if (isAbort(e)) return;
        cur.loading = false;
        var fbs = o.fallbacks || [];
        if (fbs.length) {
          var next = fbs.shift();
          toast(t('brFallback', { e: apiErr(e), path: next }));
          load(next, { fallbacks: fbs, focusList: o.focusList });
          return;
        }
        cur.error = apiErr(e);
        renderList();
        toast(cur.error, 'err');
      });
    }
    function pickSelected() {
      if (!cur.sel) { toast(t('errEmpty'), 'err'); return; }
      var p = cur.sel;
      closeModal();
      opts.onPick(p);
    }
    function clickItem(it) {
      if (!it) return;
      var nav = it.getAttribute('data-nav');
      if (nav) { cur.sel = null; load(nav, { focusList: true }); return; }
      var en = cur.entries[parseInt(it.getAttribute('data-i'), 10)];
      if (!en) return;
      if (en.dir) { load(en.path, { focusList: true }); return; }
      if (mode === 'file') { cur.sel = en.path; renderList(); focusList(); }
      else if (mode === 'save') {
        cur.sel = en.path;
        var nm = $('brName'); if (nm) nm.value = en.name;
        renderList(); focusList();
      }
    }
    function activateItem(it) {
      if (!it) return;
      var nav = it.getAttribute('data-nav');
      if (nav) { load(nav, { focusList: true }); return; }
      var en = cur.entries[parseInt(it.getAttribute('data-i'), 10)];
      if (!en) return;
      if (en.dir) { load(en.path, { focusList: true }); return; }
      if (mode === 'file') {
        if (cur.sel === en.path) pickSelected();
        else { cur.sel = en.path; renderList(); focusList(); }
      } else if (mode === 'save') {
        cur.sel = en.path;
        var nm = $('brName'); if (nm) { nm.value = en.name; renderList(); try { nm.focus(); nm.select(); } catch (e) {} }
      }
    }
    function dblItem(it) {
      if (!it) return;
      var nav = it.getAttribute('data-nav');
      if (nav) { load(nav, { focusList: true }); return; }
      var en = cur.entries[parseInt(it.getAttribute('data-i'), 10)];
      if (!en) return;
      if (en.dir) { load(en.path, { focusList: true }); return; }
      if (mode === 'file') { cur.sel = en.path; pickSelected(); }
      else if (mode === 'save') {
        cur.sel = en.path;
        var nm = $('brName'); if (nm) nm.value = en.name;
        renderList();
        var n2 = $('brName'); if (n2) { try { n2.focus(); n2.select(); } catch (e) {} }
      }
    }
    function choose() {
      var b = $('brChoose');
      if (b && b.disabled) return;
      if (mode === 'dir') {
        if (!cur.path) { toast(t('errEmpty'), 'err'); return; }
        var p = cur.path; closeModal(); opts.onPick(p); return;
      }
      if (mode === 'file') { pickSelected(); return; }
      var nmEl = $('brName');
      var nm = (nmEl && nmEl.value || '').trim();
      if (!nm) { toast(t('errEmpty'), 'err'); if (nmEl) nmEl.focus(); return; }
      if (!cur.path) { toast(t('errEmpty'), 'err'); return; }
      var outp = /^\//.test(nm) ? nm : joinPath(cur.path, nm);
      closeModal(); opts.onPick(outp);
    }
    function go() {
      var p = $('brPath').value.trim();
      if (!p) { toast(t('errEmpty'), 'err'); $('brPath').focus(); return; }
      cur.sel = null;
      var fbs = [];
      var cand = [dirname(p), S.home || '', '/'];
      for (var i = 0; i < cand.length; i++) if (cand[i] && cand[i] !== '.' && cand[i] !== p && fbs.indexOf(cand[i]) < 0) fbs.push(cand[i]);
      load(p, { fallbacks: fbs, focusList: true });
    }
    var body = '<div class="browser">' +
      '<div class="browser-path"><input id="brPath" class="inp" value="' + esc(cur.input) + '" spellcheck="false" autocomplete="off" aria-label="' + esc(t('pathLabel')) + '" placeholder="' + esc(t('pathLabel')) + '"><button id="brGo" class="btn ghost" type="button">' + esc(t('go')) + '</button></div>' +
      '<div class="browser-filter"><svg class="ico" aria-hidden="true"><use href="#i-search"/></svg><input id="brFilter" type="text" spellcheck="false" autocomplete="off" placeholder="' + esc(t('brFilterPh')) + '" aria-label="' + esc(t('filterAria')) + '"><button id="brFilterClear" class="icon-x sm hidden" type="button" aria-label="' + esc(t('filterClear')) + '" title="' + esc(t('filterClear')) + '"><svg class="ico" aria-hidden="true"><use href="#i-x"/></svg></button></div>' +
      '<div class="browser-list" id="brList" role="listbox" aria-label="' + esc(opts.title || '') + '" tabindex="-1"></div>' +
      (isSave ? '<div class="rowline"><label class="row-label" for="brName">' + esc(t('fileName')) + '</label><input id="brName" class="inp" spellcheck="false" autocomplete="off" value="' + esc(opts.name || '') + '"></div>' : '') +
      '</div>';
    var actions = [{ label: t('cancel'), cls: 'ghost', act: closeModal }];
    if (mode === 'dir') actions.push({ label: t('chooseFolder'), cls: 'primary', id: 'brChoose', act: choose });
    else if (mode === 'file') actions.push({ label: t('choose'), cls: 'primary', id: 'brChoose', act: choose });
    else actions.push({ label: t('save'), cls: 'primary', id: 'brChoose', act: choose });
    mserial = openModal(opts.title || '', body, actions, false, { initial: '#brPath', opener: opts.opener || null });
    $('brGo').addEventListener('click', go);
    $('brPath').addEventListener('keydown', function (e) {
      if (e.key === 'Enter') { e.preventDefault(); go(); }
      else if (e.key === 'Escape') { var back = cur.path || cur.input || ''; if (this.value !== back) { e.preventDefault(); e.stopPropagation(); this.value = back; } }
    });
    $('brFilter').addEventListener('input', function () {
      cur.filter = this.value;
      renderFilterClear();
      renderList();
    });
    $('brFilter').addEventListener('keydown', function (e) {
      if (e.key === 'Escape') {
        if (cur.filter) { e.preventDefault(); e.stopPropagation(); cur.filter = ''; this.value = ''; renderFilterClear(); renderList(); }
      } else if (e.key === 'Enter') {
        e.preventDefault();
        focusList();
      }
    });
    $('brFilterClear').addEventListener('click', function () {
      cur.filter = '';
      var f = $('brFilter'); if (f) { f.value = ''; f.focus(); }
      renderFilterClear();
      renderList();
    });
    $('brList').addEventListener('click', function (e) { clickItem(e.target.closest('.browser-item')); });
    $('brList').addEventListener('dblclick', function (e) { dblItem(e.target.closest('.browser-item')); });
    $('brList').addEventListener('keydown', function (e) {
      var items = Array.prototype.slice.call(this.querySelectorAll('.browser-item'));
      var key = e.key;
      if (key === 'ArrowDown' || key === 'ArrowUp' || key === 'Home' || key === 'End') {
        if (!items.length) return;
        e.preventDefault();
        var curIdx = items.indexOf(document.activeElement);
        var next;
        if (key === 'Home') next = 0;
        else if (key === 'End') next = items.length - 1;
        else if (key === 'ArrowDown') next = curIdx < 0 ? 0 : Math.min(items.length - 1, curIdx + 1);
        else next = curIdx < 0 ? items.length - 1 : Math.max(0, curIdx - 1);
        try { items[next].focus(); } catch (err) { items[next].focus(); }
        if (items[next].scrollIntoView) { try { items[next].scrollIntoView({ block: 'nearest' }); } catch (err2) {} }
        return;
      }
      if (key === 'Enter' || key === ' ') {
        var it = e.target.closest ? e.target.closest('.browser-item') : null;
        if (!it) return;
        e.preventDefault();
        activateItem(it);
        return;
      }
      if (key === 'Backspace') {
        if (cur.parent) { e.preventDefault(); load(cur.parent, { focusList: true }); }
      }
    });
    var nmInput = $('brName');
    if (nmInput) nmInput.addEventListener('keydown', function (e) {
      if (e.key === 'Enter') { e.preventDefault(); if (!this.value.trim()) { toast(t('errEmpty'), 'err'); return; } choose(); }
    });
    (function startLoad() {
      var fbs = [];
      var cand = [dirname(start), S.home || '', '/'];
      for (var i = 0; i < cand.length; i++) if (cand[i] && cand[i] !== '.' && cand[i] !== start && fbs.indexOf(cand[i]) < 0) fbs.push(cand[i]);
      load(start, { fallbacks: fbs });
    })();
  }

  /* ---------------- Pack / unpack / preview actions ---------------- */
  function confirmPack(opener) {
    if (S.busy) return;
    if (S.kind !== 'dir' && S.kind !== 'file') return;
    var format = $('format').value;
    if (FORMATS.indexOf(format) < 0) format = 'faw4';
    var level = parseInt($('level').value, 10);
    if ([1, 6, 9].indexOf(level) < 0) level = 6;
    var output = $('packOut').value.trim();
    if (!output) { toast(t('errEmpty'), 'err'); try { $('packOut').focus(); } catch (e) {} return; }
    var need = format === 'zip' ? '.zip' : '.faw';
    if (output.toLowerCase().slice(-need.length) !== need) {
      toast(format === 'zip' ? t('extNeedZip') : t('extNeedFaw'), 'err');
      try { $('packOut').focus(); } catch (e) {}
      return;
    }
    var f4on = format.indexOf('faw4') === 0;
    var encOn = f4on || format === 'faw5';
    var password = encOn ? $('packPassword').value : '';
    if (password.length > 1024) { toast(t('passTooLong'), 'err'); try { $('packPassword').focus(); } catch (e) {} return; }
    var recovery = encOn ? (parseInt($('packRecovery').value, 10) || 0) : 0;
    if ([0, 1, 2, 3, 5].indexOf(recovery) < 0) recovery = 0;
    var volRaw = encOn ? String($('packVolume').value).trim() : '';
    if (volRaw !== '' && (!/^\d+$/.test(volRaw) || Number(volRaw) > 1048576)) {
      toast(t('badVolume'), 'err');
      try { $('packVolume').focus(); } catch (e) {}
      return;
    }
    var volume = volRaw === '' ? 0 : Number(volRaw);
    var f4 = encOn ? { password: password, recovery: recovery, volume_mb: volume } : null;
    var cnt = packCount();
    var src = cnt > 0 ? t('sourceSel', { n: cnt }) : (t('sourceCur') + ': ' + S.path);
    var chips = [];
    if (f4) {
      if (format === 'faw5') chips.push(chip(t('chipDedup'), 'chip-codec'));
      chips.push(chip(password ? t('chipEnc') : t('chipNoEnc'), password ? 'chip-enc' : 'chip-muted'));
      if (encOn) {
        chips.push(chip(recovery > 0 ? t('chipRec', { n: recovery }) : t('chipNoRec'), recovery > 0 ? 'chip-rec' : 'chip-muted'));
        chips.push(chip(volume > 0 ? t('chipVol', { n: volume }) : t('chipNoVol'), volume > 0 ? 'chip-vol' : 'chip-muted'));
      }
    }
    var body = '<div class="confirm">' +
      '<div class="confirm-grid">' +
        '<div class="confirm-row"><span class="k">' + esc(t('source')) + '</span><span class="v">' + esc(src) + '</span></div>' +
        '<div class="confirm-row"><span class="k">' + esc(t('formatW')) + '</span><span class="v">' + esc(formatName(format)) + '</span></div>' +
        '<div class="confirm-row"><span class="k">' + esc(t('levelW')) + '</span><span class="v">' + esc(levelName(String(level))) + '</span></div>' +
        '<div class="confirm-row"><span class="k">' + esc(t('outputW')) + '</span><span class="v mono">' + esc(output) + '</span></div>' +
        (f4 ? '<div class="confirm-row"><span class="k">' + (format === 'faw5' ? 'FAW 5' : 'FAW 4') + '</span><span class="v"><span class="chips">' + chips.join('') + '</span></span></div>' : '') +
      '</div>' +
      '<label class="check-card" for="pkSkip"><input type="checkbox" id="pkSkip"><span>' + esc(t('skipScan')) + '</span></label>' +
      '<div class="note" id="pkWarn">' + esc(t('skipWarn')) + '</div>' +
      '<div class="warn hidden" id="pkRisk">' + esc(t('skipWarn2')) + '</div>' +
      '</div>';
    openModal(t('packConfirmTitle'), body, [
      { label: t('cancel'), cls: 'ghost', id: 'pkCancel', act: closeModal },
      { label: t('packGo'), cls: 'primary', id: 'pkGo', act: function () { runPack($('pkSkip').checked, format, level, output, f4); } }
    ], false, { initial: '#pkGo', opener: opener || null });
    $('pkSkip').addEventListener('change', function () {
      var on = this.checked;
      $('pkRisk').classList.toggle('hidden', !on);
      $('pkGo').textContent = on ? t('packRisk') : t('packGo');
      $('pkGo').className = 'btn ' + (on ? 'danger' : 'primary');
    });
  }
  function runPack(skip, format, level, output, f4) {
    if (S.busy) return;
    closeModal();
    var inputs = (S.kind === 'dir' && S.sel.size > 0) ? Array.from(S.sel) : [S.path];
    var detail = output + ' · ' + formatName(format) + ' · ' + levelName(String(level));
    var firstInput = inputs.length === 1 ? inputs[0] : '';
    var run = startRun({ title: t('packing'), detail: detail, safeName: output, input: firstInput, output: output, cancel: true, progress: true, kind: 'pack' });
    var payload = { paths: inputs, format: format, level: level, output: output, skip_scan: !!skip };
    if (f4) { payload.password = f4.password; payload.recovery = f4.recovery; payload.volume_mb = f4.volume_mb; }
    api('/api/pack', payload, { signal: run.signal, headers: { 'X-Fawusk-Operation': run.operationID } }).then(function (j) {
      if (!isCurrentRun(run)) return;
      endRun(run, j.ok ? 'done' : 'failed');
      run.applied = true;
      if (j.av) S.av = j.av;
      if (j.ok) {
        var out = j.output || output;
        S.lastPackedOutput = out;
        toast(t('packedStats', { out: out, t: fmtDur(run.elapsedMs) }), 'ok');
        setPwValue('packPassword', '');
        if (S.kind === 'dir') { openDir(S.path); return; }
        S.outTouched = false;
        renderAll();
        return;
      }
      toast(j.error || t('errOpen'), 'err');
      if (j.av) { S.av = j.av; showReport(j.error); }
    }).catch(function (e) {
      if (!isCurrentRun(run)) { if (run.applied && !isAbort(e)) toast(apiErr(e), 'err'); return; }
      endRun(run, isAbort(e) ? 'cancelled' : 'failed');
      if (isAbort(e)) return;
      toast(apiErr(e), 'err');
    });
  }

  function unpackStats(selected) {
    var all = !selected || !selected.length;
    var exact = {}, dirs = [];
    if (!all) {
      for (var s = 0; s < selected.length; s++) {
        if (selected[s].directory) dirs.push(String(selected[s].name).replace(/\/?$/, '/'));
        else exact[selected[s].name] = true;
      }
    }
    var bytes = 0, known = true, count = 0;
    for (var i = 0; i < S.entries.length; i++) {
      var e = S.entries[i];
      if (e.dir) continue;
      var take = all;
      if (!take) {
        if (exact[e.name]) take = true;
        else {
          for (var d = 0; d < dirs.length; d++) if (e.name.indexOf(dirs[d]) === 0) { take = true; break; }
        }
      }
      if (!take) continue;
      count++;
      if (e.size_known) bytes += Number(e.size) || 0; else known = false;
    }
    return { bytes: bytes, allKnown: known && count > 0, count: count };
  }
  function doUnpack(selected) {
    if (S.busy) return;
    if (S.kind !== 'archive' || isLockedCode()) return;
    if (!S.av || !S.av.permitted) return;
    var dest = $('unpackDest').value.trim();
    if (!dest) { toast(t('errEmpty'), 'err'); var de = $('unpackDest'); if (de) de.focus(); return; }
    if (selected && !selected.length) { toast(t('noSel'), 'err'); return; }
    var pw = $('unpackPassword').value;
    var stat = unpackStats(selected);
    var run = startRun({ title: t('unpacking'), detail: dest, input: S.path, output: dest, cancel: true, progress: true, kind: 'unpack' });
    if (stat && stat.allKnown) run.finalDone = stat.bytes;
    var body = { path: S.path, dest: dest, password: pw };
    if (selected && selected.length) body.selected = selected;
    api('/api/unpack', body, { signal: run.signal, headers: { 'X-Fawusk-Operation': run.operationID } }).then(function (j) {
      if (!isCurrentRun(run)) return;
      endRun(run, j.ok ? 'done' : 'failed');
      run.applied = true;
      finishUnpack(j, selected, dest, stat, run.elapsedMs, pw);
    }).catch(function (e) {
      if (!isCurrentRun(run)) { if (run.applied && !isAbort(e)) toast(apiErr(e), 'err'); return; }
      endRun(run, isAbort(e) ? 'cancelled' : 'failed');
      if (isAbort(e)) return;
      toast(apiErr(e), 'err');
    });
  }
  function finishUnpack(j, selected, dest, stat, elapsedMs, pw) {
    if (!j || typeof j !== 'object') { toast(t('badResp'), 'err'); renderAll(); return; }
    if (j.ok) {
      if (pw && S.path) mgrSetPassword(S.path, pw);
      if (j.av) S.av = j.av;
      setPwValue('unpackPassword', '');
      var outDest = j.dest || dest;
      var msg;
      if (stat && stat.allKnown && stat.bytes > 0 && elapsedMs > 0) {
        msg = t('unpackedOkStats', { dest: outDest, size: fmtBytes(stat.bytes, true), t: fmtDur(elapsedMs), speed: fmtSpeed((stat.bytes / elapsedMs) * 1000) });
      } else {
        msg = t('unpackedOk') + ': ' + outDest;
      }
      $('unpackDest').value = nextDestName(outDest);
      S.unpackInit = true;
      renderAll();
      toast(msg, 'ok');
      return;
    }
    var code = j.code || '';
    if (code === 'password_required' && !pw) {
      renderAll();
      promptUnpackPassword(selected, dest, stat);
      return;
    }
    if (code === 'wrong_password' || code === 'password_required') {
      renderAll();
      toast(t('wrongPass'), 'err');
      var f = $('unpackPassword');
      if (f) { f.focus(); try { f.select(); } catch (e) {} }
      return;
    }
    // Keep the current archive scan status for password errors: a blocked report
    // returned with a wrong-password reply must not lock the extraction controls.
    if (j.av) S.av = j.av;
    renderAll();
    toast(j.error || t('errOpen'), 'err');
    if (j.av) showReport(j.error);
  }
  function doPreview(name) {
    if (S.busy) return;
    var pw = S.kind === 'archive' ? $('unpackPassword').value : '';
    if (S.kind === 'archive' && S.encrypted && !pw) {
      toast(t('passNeeded'), 'err');
      var pf = $('unpackPassword');
      if (pf) pf.focus();
      return;
    }
    var run = startRun({ title: t('previewing'), detail: name, input: S.path, output: name, cancel: true, kind: 'preview' });
    var opt = { method: 'POST', headers: { 'X-Fawusk-Token': TOKEN, 'Content-Type': 'application/json' }, body: JSON.stringify({ path: S.path, name: name, password: pw }), credentials: 'same-origin' };
    if (run.signal) opt.signal = run.signal;
    fetch('/api/preview', opt).then(function (r) {
      if (!r.ok) {
        return r.text().then(function (txt) {
          var j = null; try { j = txt ? JSON.parse(txt) : null; } catch (e) {}
          throw new Error(apiErrorMessage(r.status, j, r.statusText));
        });
      }
      return r.blob();
    }, function (netErr) {
      if (isAbort(netErr) || (netErr && netErr.name === 'AbortError')) { var ae = new Error('aborted'); ae.name = 'AbortError'; throw ae; }
      throw new Error(t('netErr'));
    }).then(function (blob) {
      if (!isCurrentRun(run)) return;
      run.finalDone = blob.size || 0;
      endRun(run, 'done');
      run.applied = true;
      var base = basename(name).replace(/[\\/:*?"<>|]/g, '_');
      var ext = extOf(name);
      var url = URL.createObjectURL(blob);
      var a = document.createElement('a');
      a.href = url;
      if (ext === '.docx' || ext === '.xlsx' || ext === '.pptx') { a.download = base; } else { a.target = '_blank'; a.rel = 'noopener'; }
      document.body.appendChild(a); a.click(); a.remove();
      setTimeout(function () { URL.revokeObjectURL(url); }, 60000);
      toast(t('previewOpened'), 'ok');
    }).catch(function (e) {
      if (!isCurrentRun(run)) { if (run.applied && !isAbort(e)) toast(apiErr(e), 'err'); return; }
      endRun(run, isAbort(e) ? 'cancelled' : 'failed');
      if (isAbort(e)) return;
      toast(apiErr(e), 'err');
    });
  }

  /* ---------------- Updates ---------------- */
  function updIsLatestMessage(msg) {
    var s = String(msg || '').trim();
    return /последняя версия/i.test(s) || /latest version installed/i.test(s);
  }
  function stopUpdatePoll() {
    if (updPollTimer) { clearTimeout(updPollTimer); updPollTimer = null; }
    updPollGen++;
  }
  function isUpdViewAlive(state) {
    if (!state || updView !== state) return false;
    var modal = $('modal');
    return !!(modal && !modal.classList.contains('hidden') && modalSerial === state.mserial);
  }
  function setUpdRelLink(url) {
    var rel = $('updFlowRel');
    if (!rel) return;
    var safe = safeUrl(url);
    if (safe) {
      rel.href = safe;
      rel.textContent = t('updOpenRelease');
      rel.classList.remove('hidden');
    } else {
      rel.classList.add('hidden');
      rel.removeAttribute('href');
      rel.textContent = '';
    }
  }
  function setUpdButtons(installVisible, installDisabled, laterLabel, laterDisabled) {
    var ib = $('updInstallBtn'), lb = $('updLaterBtn');
    if (ib) {
      ib.classList.toggle('hidden', !installVisible);
      ib.disabled = !!installDisabled;
      ib.textContent = t('updInstallClose');
    }
    if (lb) {
      lb.disabled = !!laterDisabled;
      lb.textContent = laterLabel;
    }
  }
  function setUpdProgress(mode, pct) {
    var prog = $('updProgress'), bar = $('updProgressBar');
    if (!prog || !bar) return;
    if (mode === 'hidden') {
      prog.className = 'upd-progress hidden';
      return;
    }
    if (mode === 'indeterminate') {
      prog.className = 'upd-progress indeterminate';
      bar.style.width = '0%';
      prog.removeAttribute('aria-valuenow');
      return;
    }
    var p = Math.max(0, Math.min(100, Math.round(Number(pct) || 0)));
    prog.className = 'upd-progress';
    prog.setAttribute('aria-valuenow', String(p));
    bar.style.width = p + '%';
  }
  function renderUpdateFlow(state, job) {
    if (!isUpdViewAlive(state)) return;
    job = job || {};
    var flow = $('updFlow'), statusEl = $('updFlowStatus'), detailEl = $('updFlowDetail');
    if (!flow || !statusEl || !detailEl) return;
    var phase = String(job.phase || 'idle');
    if (phase === 'idle') phase = 'checking';
    var label = job.label || state.label || '';
    if (label) state.label = label;
    var jobUrl = safeUrl(job.url);
    if (jobUrl) state.url = jobUrl;
    state.phase = phase;
    flow.className = 'upd-flow';
    if (phase === 'checking') {
      flow.classList.add('checking');
      statusEl.textContent = t('updPhaseChecking');
      detailEl.textContent = label ? t('updFlowVersion', { v: label }) : '';
      setUpdProgress('indeterminate');
      setUpdRelLink('');
      setUpdButtons(false, true, t('updLater'), false);
      return;
    }
    if (phase === 'downloading') {
      flow.classList.add('downloading');
      var pct = Math.max(0, Math.min(100, Math.round(Number(job.percent) || 0)));
      var done = Number(job.done) || 0, total = Number(job.total) || 0;
      statusEl.textContent = t('updPhaseDownloading', { p: pct, done: fmtBytes(done, total > 0 || done > 0), total: fmtBytes(total, total > 0) });
      detailEl.textContent = label ? t('updFlowVersion', { v: label }) : '';
      setUpdProgress('determinate', pct);
      setUpdRelLink('');
      setUpdButtons(false, true, t('updLater'), false);
      return;
    }
    if (phase === 'ready') {
      flow.classList.add('ready');
      statusEl.textContent = t('updFlowReady', { v: label || 'Fawusk' });
      detailEl.textContent = '';
      setUpdProgress('determinate', 100);
      setUpdRelLink(state.url || '');
      setUpdButtons(true, false, t('updLater'), false);
      return;
    }
    if (phase === 'installing') {
      flow.classList.add('installing');
      statusEl.textContent = t('updPhaseInstalling');
      detailEl.textContent = label ? t('updFlowVersion', { v: label }) : '';
      setUpdProgress('determinate', 100);
      setUpdRelLink('');
      setUpdButtons(true, true, t('updLater'), true);
      return;
    }
    if (phase === 'closing') {
      flow.classList.add('closing');
      statusEl.textContent = t('updPhaseClosing');
      detailEl.textContent = '';
      setUpdProgress('determinate', 100);
      setUpdRelLink('');
      setUpdButtons(true, true, t('updLater'), true);
      return;
    }
    renderUpdateError(state, job.error || '');
  }
  function renderUpdateLatest(state) {
    if (!isUpdViewAlive(state)) return;
    state.phase = 'latest';
    var flow = $('updFlow'), statusEl = $('updFlowStatus'), detailEl = $('updFlowDetail');
    if (!flow || !statusEl || !detailEl) return;
    flow.className = 'upd-flow latest';
    statusEl.textContent = t('updFlowLatest');
    detailEl.textContent = S.version ? t('updFlowVersion', { v: S.version }) : '';
    setUpdProgress('hidden');
    setUpdRelLink('');
    setUpdButtons(false, true, t('close'), false);
  }
  function renderUpdateError(state, msg) {
    if (!isUpdViewAlive(state)) return;
    state.phase = 'error';
    var flow = $('updFlow'), statusEl = $('updFlowStatus'), detailEl = $('updFlowDetail');
    if (!flow || !statusEl || !detailEl) return;
    flow.className = 'upd-flow error';
    statusEl.textContent = t('updFlowError');
    detailEl.textContent = String(msg || '') || t('updFlowErrorUnknown');
    setUpdProgress('hidden');
    setUpdRelLink(state.url || '');
    setUpdButtons(false, true, t('close'), false);
  }
  function applyUpdateJob(state, job) {
    if (!isUpdViewAlive(state)) return;
    job = job || {};
    state.job = job;
    var phase = String(job.phase || 'idle');
    if (phase === 'error') {
      if (updIsLatestMessage(job.error)) renderUpdateLatest(state);
      else renderUpdateError(state, job.error || '');
      return;
    }
    renderUpdateFlow(state, job);
  }
  function startUpdatePoll(state) {
    stopUpdatePoll();
    var gen = updPollGen;
    function alive() { return gen === updPollGen && isUpdViewAlive(state); }
    function schedule(fn, ms) {
      if (!alive()) return;
      if (updPollTimer) { clearTimeout(updPollTimer); updPollTimer = null; }
      updPollTimer = setTimeout(function () {
        updPollTimer = null;
        if (!alive()) return;
        fn();
      }, ms);
    }
    function continuePolling() {
      if (state.phase === 'checking' || state.phase === 'downloading') schedule(poll, UPD_POLL_MS);
    }
    function poll() {
      if (!alive() || state.installing || state.closing) return;
      api('/api/update-status', {}).then(function (j) {
        if (!alive()) return;
        if (!j || j.ok === false) { renderUpdateError(state, (j && j.error) || ''); return; }
        applyUpdateJob(state, j.job || {});
        continuePolling();
      }).catch(function (e) {
        if (!alive()) return;
        if (state.installing || state.closing) return;
        renderUpdateError(state, apiErr(e));
      });
    }
    api('/api/update-start', {}).then(function (j) {
      if (!alive()) return;
      if (!j || j.ok === false) { renderUpdateError(state, (j && j.error) || ''); return; }
      applyUpdateJob(state, j.job || {});
      continuePolling();
    }).catch(function (e) {
      if (!alive()) return;
      renderUpdateError(state, apiErr(e));
    });
  }
  function installWebUpdate() {
    var state = updView;
    if (!state || state.phase !== 'ready' || state.installing || state.closing) return;
    state.installing = true;
    stopUpdatePoll();
    renderUpdateFlow(state, { phase: 'installing', label: state.label, url: state.url });
    api('/api/update-install', {}).then(function (j) {
      if (!isUpdViewAlive(state)) return;
      if (j && j.ok === false) { state.installing = false; renderUpdateError(state, j.error || ''); return; }
      state.closing = true;
      renderUpdateFlow(state, { phase: 'closing', label: state.label, url: state.url });
    }).catch(function (e) {
      if (!isUpdViewAlive(state)) return;
      if (e && e.network) {
        state.closing = true;
        renderUpdateFlow(state, { phase: 'closing', label: state.label, url: state.url });
        return;
      }
      state.installing = false;
      renderUpdateError(state, apiErr(e));
    });
  }
  function startWebUpdate(label, url) {
    queuedUpdate = null;
    stopUpdatePoll();
    updView = null;
    var modal = $('modal');
    if (modal && !modal.classList.contains('hidden')) closeModal();
    var state = {
      label: String(label || ''),
      url: safeUrl(url),
      phase: 'checking',
      job: null,
      installing: false,
      closing: false,
      mserial: 0
    };
    var body = '<div class="upd-flow checking" id="updFlow">' +
      '<div class="upd-flow-head">' +
        '<div class="upd-flow-ico" aria-hidden="true"><svg class="ico"><use href="#i-update"/></svg></div>' +
        '<div class="upd-flow-main">' +
          '<div class="upd-flow-status" id="updFlowStatus" role="status" aria-live="polite">' + esc(t('updPhaseChecking')) + '</div>' +
          '<div class="upd-flow-detail" id="updFlowDetail"></div>' +
        '</div>' +
      '</div>' +
      '<div class="upd-progress indeterminate" id="updProgress" role="progressbar" aria-label="' + esc(t('updTitle')) + '" aria-valuemin="0" aria-valuemax="100"><div class="upd-progress-bar" id="updProgressBar"></div></div>' +
      '<a class="upd-rel-link hidden" id="updFlowRel" target="_blank" rel="noopener noreferrer"></a>' +
    '</div>';
    state.mserial = openModal(t('updTitle'), body, [
      { label: t('updInstallClose'), cls: 'primary hidden', id: 'updInstallBtn', act: function () { installWebUpdate(); } },
      { label: t('updLater'), cls: 'ghost', id: 'updLaterBtn', act: function () { closeModal(); } }
    ], 'narrow', { initial: '#updLaterBtn' });
    updView = state;
    renderUpdateFlow(state, { phase: 'checking', label: state.label, url: state.url });
    startUpdatePoll(state);
  }
  function setUpdateResult(kind, title, sub, url, linkLabel, canInstall, updateLabel) {
    var box = $('updResult');
    if (!box) return;
    box.className = 'upd-result ' + kind;
    var ico = kind === 'error' ? 'i-alert' : (kind === 'available' ? 'i-update' : 'i-check');
    var html = '';
    if (kind === 'loading') html += '<span class="mini-spin" aria-hidden="true"></span>';
    else html += '<svg class="ico" aria-hidden="true"><use href="#' + ico + '"/></svg>';
    html += '<div class="upd-result-txt"><div class="upd-result-title">' + esc(title) + '</div>';
    if (sub) html += '<div class="upd-result-sub">' + esc(sub) + '</div>';
    var safe = safeUrl(url);
    var install = kind === 'available' && !!canInstall;
    if (safe || install) {
      html += '<div class="upd-result-act">';
      if (install) {
        html += '<button type="button" class="btn primary" id="updStartBtn">' + esc(t('updDownloadInstall')) + '</button>';
        if (safe) html += '<a class="upd-rel-link" href="' + esc(safe) + '" target="_blank" rel="noopener noreferrer">' + esc(t('updOpenRelease')) + '</a>';
      } else if (safe) {
        html += '<a class="btn primary" href="' + esc(safe) + '" target="_blank" rel="noopener noreferrer">' + esc(linkLabel || t('updUpdate')) + '</a>';
      }
      html += '</div>';
    }
    html += '</div>';
    box.innerHTML = html;
    box.classList.remove('hidden');
    if (install) {
      var btn = $('updStartBtn');
      if (btn) btn.addEventListener('click', function () { startWebUpdate(updateLabel || '', safe); });
    }
  }
  function snoozeUpdate(label) {
    api('/api/update-snooze', { version: label || '' }).catch(function () {});
    closeModal();
  }
  function showUpdatePrompt(label, url, canInstall) {
    url = safeUrl(url);
    var can = !!canInstall;
    var body = '<div class="upd-prompt">' +
      '<div class="upd-prompt-ico" aria-hidden="true"><svg class="ico"><use href="#i-update"/></svg></div>' +
      '<div class="upd-prompt-txt">' +
      '<p class="upd-lead">' + esc(t('updPrompt', { v: label || '' })) + '</p>' +
      '<p class="note">' + esc(can ? t('updPromptNoteInstall') : t('updPromptNote')) + '</p>' +
      '</div></div>';
    openModal(t('updTitle'), body, [
      { label: t('updLater'), cls: 'ghost', id: 'updLater', act: function () { snoozeUpdate(label); } },
      { label: t('updUpdate'), cls: 'primary', id: 'updGo', act: function () {
        if (can) { startWebUpdate(label, url); return; }
        closeModal(); if (url) window.open(url, '_blank', 'noopener');
      } }
    ], 'narrow', { initial: '#updGo', onDismiss: function () { snoozeUpdate(label); } });
  }

  /* ---------------- Settings / quit ---------------- */
  function showSettings(opener) {
    var s = S.settings || {};
    var body =
      '<div class="tabs" role="tablist" aria-label="' + esc(t('settingsTitle')) + '">' +
        '<button type="button" class="tab active" role="tab" id="tabGen" aria-controls="paneGen" aria-selected="true" tabindex="0"><svg class="ico" aria-hidden="true"><use href="#i-sliders"/></svg><span>' + esc(t('settingsTabGeneral')) + '</span></button>' +
        '<button type="button" class="tab" role="tab" id="tabUpd" aria-controls="paneUpd" aria-selected="false" tabindex="-1"><svg class="ico" aria-hidden="true"><use href="#i-update"/></svg><span>' + esc(t('settingsTabUpdates')) + '</span></button>' +
      '</div>' +
      '<div id="paneGen" class="tab-pane" role="tabpanel" aria-labelledby="tabGen">' +
        '<div class="form-row">' +
          '<label class="form-label" for="stLang">' + esc(t('language')) + '</label>' +
          '<div class="form-control"><select id="stLang" class="sel"><option value="RU">Русский</option><option value="EN">English</option></select></div>' +
        '</div>' +
        '<div class="form-row">' +
          '<label class="form-label" for="stCpu">' + esc(t('cpu')) + '</label>' +
          '<div class="form-control"><select id="stCpu" class="sel">' +
            '<option value="0">' + esc(t('auto')) + '</option><option value="1">1</option><option value="2">2</option><option value="4">4</option></select></div>' +
        '</div>' +
        '<div class="form-row">' +
          '<label class="form-label" for="stMem">' + esc(t('mem')) + '</label>' +
          '<div class="form-control"><select id="stMem" class="sel">' +
            '<option value="256">256 MiB</option><option value="512">512 MiB</option><option value="1024">1024 MiB</option><option value="2048">2048 MiB</option></select></div>' +
        '</div>' +
                '<div class="form-row"><label for="stWeak">' + esc(weakText('Режим слабого ПК', 'Weak PC mode')) + '</label><label><input type="checkbox" id="stWeak"> ' + esc(weakText('Убрать сложные иконки и анимации, снизить расход ресурсов', 'Remove complex icons and animations, lower resource use')) + '</label></div>' +
'<div class="hint-box">' + esc(t('noteRes')) + '</div>' +
      '</div>' +
      '<div id="paneUpd" class="tab-pane hidden" role="tabpanel" aria-labelledby="tabUpd">' +
        '<div class="upd-card">' +
          '<div class="upd-card-ico" aria-hidden="true"><svg class="ico"><use href="#i-update"/></svg></div>' +
          '<div class="upd-card-txt"><div class="upd-k">' + esc(t('updCurrent')) + '</div><div class="upd-v">' + esc(S.version || '—') + '</div></div>' +
        '</div>' +
        '<p class="note upd-note">' + esc(t('updNote')) + '</p>' +
        '<div class="upd-check-row">' +
          '<button type="button" class="btn primary" id="updCheckBtn"><svg class="ico" aria-hidden="true"><use href="#i-update"/></svg><span id="updCheckLabel">' + esc(t('updCheckBtn')) + '</span></button>' +
        '</div>' +
        '<div id="updResult" class="upd-result hidden" role="status" aria-live="polite"></div>' +
      '</div>';
    var mserial = openModal(t('settingsTitle'), body, [
      { label: t('cancel'), cls: 'ghost', id: 'stCancel', act: closeModal },
      { label: t('saveS'), cls: 'primary', id: 'stSave', act: saveSettings }
    ], false, { initial: '#tabGen', opener: opener || null });
    var checkSeq = 0;
    $('stLang').value = s.language || S.lang || 'RU';
    $('stCpu').value = String(settingCpu(s));
    $('stMem').value = String(settingMem(s));
      $('stWeak').checked = !!s.weak_pc;

    function selectTab(idx) {
      var tabs = [$('tabGen'), $('tabUpd')], panes = [$('paneGen'), $('paneUpd')];
      if (!tabs[0] || !tabs[1]) return;
      for (var i = 0; i < 2; i++) {
        var on = i === idx;
        tabs[i].classList.toggle('active', on);
        tabs[i].setAttribute('aria-selected', on ? 'true' : 'false');
        tabs[i].tabIndex = on ? 0 : -1;
        panes[i].classList.toggle('hidden', !on);
      }
    }
    function saveSettings() {
      var btn = $('stSave');
      if (btn && btn.disabled) return;
      var langEl = $('stLang'), cpuEl = $('stCpu'), memEl = $('stMem');
      if (!langEl || !cpuEl || !memEl) return;
      var payload = { language: langEl.value, cpu: parseInt(cpuEl.value, 10), memory_mib: parseInt(memEl.value, 10), weak_pc: !!($('stWeak') && $('stWeak').checked), weak_pc_prompted: true };
      var seq = ++settingsReqSeq;
      if (btn) { btn.disabled = true; btn.textContent = t('saving'); }
      api('/api/settings', payload).then(function (j) {
        if (seq !== settingsReqSeq) return;
        S.settings = j.settings || payload;
        S.lang = (j.settings && j.settings.language) || payload.language;
        if (mserial === modalSerial) closeModal();
        toast(t('saved'), 'ok');
        renderAll();
      }).catch(function (e) {
        if (seq !== settingsReqSeq) return;
        if (mserial === modalSerial) {
          var b = $('stSave');
          if (b) { b.disabled = false; b.textContent = t('saveS'); }
        }
        toast(apiErr(e), 'err');
      });
    }
    $('tabGen').addEventListener('click', function () { selectTab(0); });
    $('tabUpd').addEventListener('click', function () { selectTab(1); });
    $('modalBody').querySelector('.tabs').addEventListener('keydown', function (e) {
      var activeTab = document.activeElement;
      var idx = activeTab === $('tabUpd') ? 1 : (activeTab === $('tabGen') ? 0 : -1);
      if (idx < 0) return;
      var next = -1;
      if (e.key === 'ArrowRight' || e.key === 'ArrowDown') next = (idx + 1) % 2;
      else if (e.key === 'ArrowLeft' || e.key === 'ArrowUp') next = (idx + 1) % 2;
      else if (e.key === 'Home') next = 0;
      else if (e.key === 'End') next = 1;
      if (next >= 0) {
        e.preventDefault();
        selectTab(next);
        (next === 0 ? $('tabGen') : $('tabUpd')).focus();
      }
    });
    $('updCheckBtn').addEventListener('click', function () {
      var btn = this;
      if (btn.disabled) return;
      if (mserial !== modalSerial) return;
      var seq = ++checkSeq;
      btn.disabled = true;
      btn.classList.add('is-loading');
      var lbl = $('updCheckLabel');
      if (lbl) lbl.textContent = t('updChecking');
      setUpdateResult('loading', t('updChecking'), t('updCheckSub'));
      function finish() {
        if (seq !== checkSeq || mserial !== modalSerial) return;
        var b = $('updCheckBtn');
        if (!b) return;
        b.disabled = false;
        b.classList.remove('is-loading');
        var l = $('updCheckLabel');
        if (l) l.textContent = t('updCheckBtn');
      }
      api('/api/update-check', {}).then(function (j) {
        if (seq !== checkSeq || mserial !== modalSerial) return;
        finish();
        j = j || {};
        if (j.error) { setUpdateResult('error', t('updFailed') + j.error); return; }
        if (!j.available) { setUpdateResult('ok', t('updLatest') + (j.current || S.version || '')); return; }
        var label = j.label || j.tag || '';
        var can = !!j.can_install;
        setUpdateResult('available', t('updAvailable') + label, can ? t('updPromptNoteInstall') : t('updPromptNote'), j.url || '', t('updUpdate'), can, label);
      }).catch(function (e) {
        if (seq !== checkSeq || mserial !== modalSerial) return;
        finish();
        setUpdateResult('error', t('updFailed') + apiErr(e));
      });
    });
  }
  function quitApp(opener) {
    var mserial = openModal(t('quitTitle'), '<p>' + esc(t('quitText')) + '</p>', [
      { label: t('cancel'), cls: 'ghost', id: 'quitCancel', act: closeModal },
      { label: t('quitYes'), cls: 'danger', id: 'quitYes', act: function () {
        var btn = $('quitYes');
        if (!btn || btn.disabled) return;
        var cb = $('quitCancel'); if (cb) cb.disabled = true;
        btn.disabled = true; btn.textContent = t('stopping');
        api('/api/quit', {}).then(function () {
          closeModal();
          document.body.classList.remove('modal-open');
          document.body.innerHTML = '<div class="stopped"><div class="stopped-card"><div class="stopped-ico" aria-hidden="true"><svg class="ico big" viewBox="0 0 24 24"><path d="M5 12.5l4.5 4.5L19 7.5" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round"/></svg></div><div class="stopped-txt" role="status">' + esc(t('stopped')) + '</div></div></div>';
        }).catch(function (e) {
          if (mserial === modalSerial) {
            var b = $('quitYes'); if (b) { b.disabled = false; b.textContent = t('quitYes'); }
            var c = $('quitCancel'); if (c) c.disabled = false;
          }
          toast(apiErr(e), 'err');
        });
      } }
    ], 'narrow', { initial: '#quitCancel', opener: opener || null });
  }
  function showShortcutsModal(opener) {
    var items = [
      ['Ctrl + O', 'kOpen'], ['Ctrl + P', 'kPack'], ['Ctrl + F', 'kSearch'], ['Ctrl + L', 'kPath'], ['F5', 'kF5'],
      ['Alt + ↑', 'kUp'], ['Backspace', 'kBackspace'], ['↑ ↓ Home End', 'kArrows'], ['Enter', 'kEnter'], ['Ctrl + A', 'kCtrlA'], ['Esc', 'kEsc']
    ];
    var html = '<p class="note keys-note">' + esc(t('kNote')) + '</p><ul class="keys-list">';
    for (var i = 0; i < items.length; i++) {
      var keys = items[i][0].split(' ');
      var combo = '';
      for (var k = 0; k < keys.length; k++) {
        if (keys[k] === '+') { combo += '<span class="keys-plus" aria-hidden="true">+</span>'; continue; }
        combo += '<kbd>' + esc(keys[k]) + '</kbd>';
      }
      html += '<li><span class="keys-desc">' + esc(t(items[i][1])) + '</span><span class="keys-combo">' + combo + '</span></li>';
    }
    html += '</ul>';
    openModal(t('keysTitle'), html, [{ label: t('close'), cls: 'primary', act: closeModal }], 'narrow', { opener: opener || null });
  }

  /* ---------------- Copy helpers ---------------- */
  function legacyCopy(text) {
    var ta = document.createElement('textarea');
    ta.value = text;
    ta.setAttribute('readonly', '');
    ta.className = 'clip-helper';
    document.body.appendChild(ta);
    var ok = false;
    try { ta.select(); ok = document.execCommand('copy'); } catch (e) { ok = false; }
    if (ta.parentNode) ta.parentNode.removeChild(ta);
    return ok;
  }
  function copyText(text) {
    if (navigator.clipboard && navigator.clipboard.writeText && window.isSecureContext) {
      return navigator.clipboard.writeText(text).then(function () { return true; }, function () { return legacyCopy(text); });
    }
    return Promise.resolve(legacyCopy(text));
  }

  /* ---------------- List / table interaction helpers ---------------- */
  function selectedRowIndex(rows) {
    for (var i = 0; i < rows.length; i++) if (S.sel.has(rows[i].key)) return i;
    return -1;
  }
  function activateRow(row) {
    if (!row || S.busy) return;
    if (row.dir) {
      if (S.kind === 'dir') openDir(row.path);
      else if (S.kind === 'archive') setArchivePrefix(String(row.name).replace(/\/?$/, '/'));
      return;
    }
    if (S.kind === 'archive') doPreview(row.name);
  }
  function sortFromTh(th) {
    var col = th.getAttribute('data-sort');
    if (S.sort.col === col) S.sort.desc = !S.sort.desc; else { S.sort.col = col; S.sort.desc = false; }
    invalidateRows();
    S.rowLimit = ROW_STEP;
    renderTable();
    renderActions();
  }
  function focusTable() {
    var tw = $('tableWrap');
    if (tw && document.activeElement !== tw) { try { tw.focus({ preventScroll: true }); } catch (e) { try { tw.focus(); } catch (e2) {} } }
  }
  function triggerPack() {
    if (S.busy) return;
    if (S.kind !== 'dir' && S.kind !== 'file') return;
    var btn = $('btnPack');
    if (!btn || btn.disabled) return;
    confirmPack(btn);
  }
  function focusFilter() {
    if (S.busy) return;
    var fi = $('filterInput');
    if (!fi) return;
    fi.focus();
    try { fi.select(); } catch (e) {}
  }
  function clearListSelection() {
    if (!S.sel.size) return false;
    S.sel = new Set();
    renderTable();
    renderActions();
    return true;
  }

  /* ---------------- Archive Manager (metadata persisted, passwords memory-only) ---------------- */
  function mgrCleanPath(value) {
    return String(value == null ? '' : value).replace(/[\u0000-\u001f\u007f]/g, '').trim().slice(0, 4096);
  }
  function mgrDefaultTitle(path) { var b = basename(path); return b || path; }
  function mgrCleanTitle(value, path) {
    var s = String(value == null ? '' : value).replace(/\s+/g, ' ').trim().slice(0, 120);
    return s || mgrDefaultTitle(path);
  }
  function mgrFind(path) {
    for (var i = 0; i < mgrItems.length; i++) if (mgrItems[i].path === path) return i;
    return -1;
  }
  function mgrTitleOf(path) { var i = mgrFind(path); return i >= 0 ? mgrItems[i].title : mgrDefaultTitle(path); }
  function mgrGetPassword(path) { return archivePw.get(path) || ''; }
  function mgrSetPassword(path, pw) {
    path = mgrCleanPath(path);
    if (!path || !pw) return;
    archivePw.set(path, String(pw).slice(0, 1024));
  }
  function mgrClearPassword(path) { archivePw.delete(mgrCleanPath(path)); }
  function mgrClearPendingUnpack(path) {
    if (!mgrPendingUnpack) return;
    if (!path || mgrPendingUnpack === mgrCleanPath(path)) mgrPendingUnpack = '';
  }
  function mgrLoad() {
    var rows = null;
    try { rows = JSON.parse(localStorage.getItem(ARCHIVES_KEY) || 'null'); } catch (e) { rows = null; }
    if (!Array.isArray(rows)) rows = [];
    var out = [], seen = {};
    for (var i = 0; i < rows.length && out.length < MGR_MAX; i++) {
      var x = rows[i];
      if (!x || typeof x !== 'object') continue;
      var path = mgrCleanPath(x.path);
      if (!path || seen[path]) continue;
      seen[path] = true;
      var added = Number(x.added), opened = Number(x.lastOpened);
      out.push({
        path: path,
        title: mgrCleanTitle(x.title, path),
        added: isFinite(added) && added > 0 ? added : 0,
        lastOpened: isFinite(opened) && opened > 0 ? opened : 0
      });
    }
    mgrItems = out;
  }
  function mgrSave() {
    var rows = [];
    for (var i = 0; i < mgrItems.length; i++) {
      var r = mgrItems[i];
      rows.push({ path: r.path, title: r.title, added: r.added || 0, lastOpened: r.lastOpened || 0 });
    }
    try { localStorage.setItem(ARCHIVES_KEY, JSON.stringify(rows)); } catch (e) {}
  }
  function mgrUpsert(path, opts) {
    opts = opts || {};
    path = mgrCleanPath(path);
    if (!path) return null;
    var idx = mgrFind(path), now = Date.now(), rec, isNew = false;
    if (idx >= 0) {
      rec = mgrItems[idx];
      mgrItems.splice(idx, 1);
      if (opts.title) rec.title = mgrCleanTitle(opts.title, path);
      if (opts.touchOpened) rec.lastOpened = now;
      if (opts.touchAdded || !rec.added) rec.added = now;
    } else {
      if (mgrItems.length >= MGR_MAX) return { full: true, path: path };
      isNew = true;
      rec = { path: path, title: mgrCleanTitle(opts.title, path), added: now, lastOpened: opts.touchOpened ? now : 0 };
    }
    mgrItems.unshift(rec);
    mgrSave();
    mgrRefreshUI();
    return { rec: rec, isNew: isNew };
  }
  function mgrTouch(path) { return mgrUpsert(path, { touchOpened: true }); }

  function mgrRefreshUI() {
    var n = mgrItems.length;
    var badge = $('mgrBadge');
    if (badge) {
      badge.textContent = n > 99 ? '99+' : String(n);
      badge.classList.toggle('hidden', n === 0);
    }
    var btn = $('btnManager');
    if (btn) {
      var label = n ? t('mgrCountAria', { n: n }) : t('mgrTitle');
      btn.title = label;
      btn.setAttribute('aria-label', label);
    }
    if (mgrOpen) mgrRenderPanel();
  }

  function mgrRowHTML(rec, idx) {
    var path = rec.path, title = rec.title;
    var meta = [];
    if (rec.lastOpened) meta.push(t('mgrOpenedAt', { d: fmtDate(Math.floor(rec.lastOpened / 1000), true) }));
    if (rec.added) meta.push(t('mgrAddedAt', { d: fmtDate(Math.floor(rec.added / 1000), true) }));
    var pid = 'mgrPw_' + idx;
    return '<li class="mgr-item" data-path="' + esc(path) + '">' +
      '<div class="mgr-item-top">' +
        '<div class="mgr-item-ico" aria-hidden="true"><svg class="ico"><use href="#i-archive"/></svg></div>' +
        '<div class="mgr-item-info">' +
          '<div class="mgr-item-titlerow"><strong class="mgr-item-title">' + esc(title) + '</strong><span class="mgr-pwstate none" data-mgr-pwstate></span></div>' +
          '<div class="mgr-item-path mono" title="' + esc(path) + '">' + esc(path) + '</div>' +
          (meta.length ? '<div class="mgr-item-meta">' + esc(meta.join(' · ')) + '</div>' : '') +
        '</div>' +
        '<button type="button" class="mgr-dots" data-mgr-menu aria-haspopup="menu" aria-expanded="false" aria-label="' + esc(t('mgrActionsFor', { name: title })) + '" title="' + esc(t('mgrMenuAria')) + '"><span aria-hidden="true">&#8942;</span></button>' +
      '</div>' +
      '<div class="mgr-pwrow">' +
        '<label class="mgr-pwlabel" for="' + pid + '">' + esc(t('mgrPwLabel')) + ' <span class="mgr-pwnote">· ' + esc(t('mgrPwNote')) + '</span></label>' +
        '<div class="pw-wrap mgr-pwwrap">' +
          '<input id="' + pid + '" class="inp pw-inp mgr-pw" type="password" autocomplete="off" maxlength="1024" spellcheck="false" placeholder="' + esc(t('mgrPassPh')) + '" data-mgr-pw>' +
          '<button type="button" class="pw-btn" data-mgr-eye aria-label="' + esc(t('showPass')) + '" title="' + esc(t('showPass')) + '" aria-pressed="false"><svg class="ico" aria-hidden="true"><use href="#i-eye"/></svg></button>' +
          '<button type="button" class="pw-btn hidden" data-mgr-clear aria-label="' + esc(t('clearField')) + '" title="' + esc(t('clearField')) + '"><svg class="ico" aria-hidden="true"><use href="#i-x"/></svg></button>' +
        '</div>' +
      '</div>' +
    '</li>';
  }

  function mgrSyncRowPw(row) {
    if (!row) return;
    var inp = row.querySelector('[data-mgr-pw]');
    var wrap = row.querySelector('.mgr-pwwrap');
    var eye = row.querySelector('[data-mgr-eye]');
    var clr = row.querySelector('[data-mgr-clear]');
    var chip = row.querySelector('[data-mgr-pwstate]');
    var has = !!(inp && inp.value.length);
    if (wrap) wrap.classList.toggle('has-val', has);
    if (clr) clr.classList.toggle('hidden', !has);
    if (chip) {
      chip.textContent = has ? t('mgrPwSet') : t('mgrPwNone');
      chip.className = 'mgr-pwstate ' + (has ? 'set' : 'none');
    }
    if (eye && inp) {
      var shown = inp.type === 'text';
      var label = t(shown ? 'hidePass' : 'showPass');
      eye.setAttribute('aria-label', label);
      eye.setAttribute('title', label);
      eye.setAttribute('aria-pressed', shown ? 'true' : 'false');
      var use = eye.querySelector('use');
      if (use) use.setAttribute('href', shown ? '#i-eye-off' : '#i-eye');
    }
  }

  function mgrRenderPanel() {
    if (!mgrOpen) return;
    mgrCloseMenu(false);
    var list = $('mgrList'), empty = $('mgrEmpty'), stat = $('mgrStat'), add = $('mgrAddCur'), addLbl = $('mgrAddLbl'), lead = $('mgrLead');
    if (!list) return;
    var titleEl = $('modalTitle');
    if (titleEl) titleEl.textContent = t('mgrTitle');
    if (lead) lead.textContent = t('mgrPrivacyNote');
    list.setAttribute('aria-label', t('mgrListAria'));
    var n = mgrItems.length;
    if (stat) stat.textContent = t('mgrSavedCount', { n: n });
    var canAdd = S.kind === 'archive' && !!S.path;
    if (add) {
      add.disabled = !canAdd;
      var tip = canAdd ? t('mgrAddTip') : t('mgrAddDisabled');
      add.title = tip;
      add.setAttribute('aria-label', tip);
    }
    if (addLbl) addLbl.textContent = t('mgrAddCurrent');
    var et = $('mgrEmptyTitle'), eh = $('mgrEmptyHint');
    if (et) et.textContent = t('mgrEmptyTitle');
    if (eh) eh.textContent = t('mgrEmptyHint');
    if (empty) empty.classList.toggle('hidden', n > 0);
    list.classList.toggle('hidden', n === 0);
    if (!n) { list.innerHTML = ''; return; }
    var html = '';
    for (var i = 0; i < n; i++) html += mgrRowHTML(mgrItems[i], i);
    list.innerHTML = html;
    var rows = list.querySelectorAll('.mgr-item');
    for (var j = 0; j < rows.length; j++) {
      var inp = rows[j].querySelector('[data-mgr-pw]');
      if (inp) inp.value = mgrGetPassword(rows[j].getAttribute('data-path'));
      mgrSyncRowPw(rows[j]);
    }
  }

  function showManager(opener) {
    if (S.busy) return;
    mgrCloseMenu(false);
    mgrRenamePath = '';
    var html = '<div class="mgr">' +
      '<div class="mgr-lead"><svg class="ico" aria-hidden="true"><use href="#i-shield"/></svg><span id="mgrLead"></span></div>' +
      '<div class="mgr-bar">' +
        '<button type="button" class="btn ghost sm" id="mgrAddCur" data-mgr-act="addcur"><svg class="ico" aria-hidden="true"><use href="#i-archive"/></svg><span id="mgrAddLbl"></span></button>' +
        '<span class="mgr-stat" id="mgrStat" aria-live="polite"></span>' +
      '</div>' +
      '<div id="mgrEmpty" class="mgr-empty hidden">' +
        '<div class="mgr-empty-ico" aria-hidden="true"><svg class="ico big"><use href="#i-archive"/></svg></div>' +
        '<div id="mgrEmptyTitle" class="mgr-empty-title"></div>' +
        '<div id="mgrEmptyHint" class="mgr-empty-hint"></div>' +
      '</div>' +
      '<ul id="mgrList" class="mgr-list"></ul>' +
    '</div>';
    openModal(t('mgrTitle'), html, [{ label: t('close'), cls: 'primary', id: 'mgrClose', act: closeModal }], true, { opener: opener || $('btnManager') || null });
    mgrOpen = true;
    mgrRenderPanel();
  }

  function mgrFindRow(path) {
    var list = $('mgrList');
    if (!list) return null;
    var rows = list.querySelectorAll('.mgr-item');
    for (var i = 0; i < rows.length; i++) if (rows[i].getAttribute('data-path') === path) return rows[i];
    return null;
  }
  function mgrFocusRow(path, what) {
    var row = mgrFindRow(path);
    if (!row) return;
    var el = row.querySelector(what === 'dots' ? '[data-mgr-menu]' : '[data-mgr-pw]');
    if (!el) return;
    try { row.scrollIntoView({ block: 'nearest' }); } catch (e) {}
    try { el.focus({ preventScroll: true }); } catch (e2) { try { el.focus(); } catch (e3) {} }
  }
  function mgrFocusPass(path) {
    var row = mgrFindRow(path);
    if (!row) return;
    var inp = row.querySelector('[data-mgr-pw]');
    if (!inp) return;
    try { row.scrollIntoView({ block: 'nearest' }); } catch (e) {}
    try { inp.focus({ preventScroll: true }); inp.select(); } catch (e2) { try { inp.focus(); } catch (e3) {} }
  }

  function mgrOpenMenu(path, btn) {
    var menu = $('mgrMenu');
    if (!menu || !btn || S.busy) return;
    if (!menu.classList.contains('hidden') && mgrMenuPath === path && mgrMenuBtn === btn) { mgrCloseMenu(true); return; }
    mgrCloseMenu(false);
    var defs = [
      ['open', 'mgrMenuOpen'],
      ['unpack', 'mgrMenuUnpack'],
      ['copy', 'mgrMenuCopy'],
      ['rename', 'mgrMenuRename'],
      ['pass', 'mgrMenuPass']
    ];
    var html = '<div class="mgr-menu-head" aria-hidden="true">' + esc(mgrTitleOf(path)) + '</div>';
    for (var i = 0; i < defs.length; i++) html += '<button type="button" class="mgr-mi" role="menuitem" tabindex="-1" data-mgr-act="' + defs[i][0] + '">' + esc(t(defs[i][1])) + '</button>';
    html += '<div class="mgr-menu-sep" role="separator"></div>' +
      '<button type="button" class="mgr-mi danger" role="menuitem" tabindex="-1" data-mgr-act="remove">' + esc(t('mgrMenuRemove')) + '</button>';
    menu.innerHTML = html;
    menu.classList.remove('hidden');
    mgrMenuPath = path;
    mgrMenuBtn = btn;
    btn.setAttribute('aria-expanded', 'true');
    var w = menu.offsetWidth, h = menu.offsetHeight;
    var r = btn.getBoundingClientRect();
    var vw = window.innerWidth || document.documentElement.clientWidth || 0;
    var vh = window.innerHeight || document.documentElement.clientHeight || 0;
    var left = Math.max(8, Math.min(r.right - w, vw - w - 8));
    var top = r.bottom + 4;
    if (top + h > vh - 8) top = Math.max(8, r.top - h - 4);
    menu.style.left = Math.round(left) + 'px';
    menu.style.top = Math.round(top) + 'px';
    var first = menu.querySelector('.mgr-mi');
    if (first) { try { first.focus({ preventScroll: true }); } catch (e) { try { first.focus(); } catch (e2) {} } }
  }
  function mgrCloseMenu(restore) {
    var menu = $('mgrMenu');
    var btn = mgrMenuBtn;
    mgrMenuPath = '';
    mgrMenuBtn = null;
    if (menu && !menu.classList.contains('hidden')) {
      menu.classList.add('hidden');
      menu.innerHTML = '';
      menu.style.left = '';
      menu.style.top = '';
    }
    if (btn) {
      btn.setAttribute('aria-expanded', 'false');
      if (restore && document.body.contains(btn) && !S.busy) { try { btn.focus({ preventScroll: true }); } catch (e) { try { btn.focus(); } catch (e2) {} } }
    }
  }

  function mgrCopyPath(path, btn) {
    copyText(path).then(function (ok) {
      toast(ok ? t('copiedPath') : t('copyFail'), ok ? 'ok' : 'err');
      if (btn && document.body.contains(btn)) { try { btn.focus({ preventScroll: true }); } catch (e) {} }
    });
  }

  function mgrRemove(path, btn) {
    var idx = mgrFind(path);
    if (idx < 0) return;
    mgrItems.splice(idx, 1);
    archivePw.delete(path);
    mgrSave();
    mgrRefreshUI();
    var n = mgrItems.length, next = null;
    if (n > 0) {
      var row = mgrFindRow(mgrItems[Math.min(idx, n - 1)].path);
      next = row ? row.querySelector('[data-mgr-menu]') : null;
    }
    if (!next) next = $('mgrClose');
    if (next && next.focus) { try { next.focus({ preventScroll: true }); } catch (e) { try { next.focus(); } catch (e2) {} } }
    toast(t('mgrRemoved'), 'ok');
  }

  function mgrRenameStart(path) {
    mgrRenamePath = path;
    var title = mgrTitleOf(path);
    var body = '<div class="mgr-rename">' +
      '<label class="mgr-rename-lbl" for="mgrRenameInput">' + esc(t('mgrRenameLabel')) + '</label>' +
      '<input id="mgrRenameInput" class="inp" type="text" maxlength="120" autocomplete="off" spellcheck="false" value="' + esc(title) + '" aria-describedby="mgrRenameHint mgrRenameErr">' +
      '<div id="mgrRenameErr" class="field-hint bad hidden" role="alert"></div>' +
      '<div id="mgrRenameHint" class="field-hint mgr-rename-hint">' + esc(t('mgrRenameHint', { path: path })) + '</div>' +
    '</div>';
    openModal(t('mgrRenameTitle'), body, [
      { label: t('cancel'), cls: 'ghost', id: 'mgrRenameCancel', act: mgrRenameCancel },
      { label: t('save'), cls: 'primary', id: 'mgrRenameSave', act: mgrRenameSave }
    ], 'narrow', { initial: '#mgrRenameInput', opener: $('btnManager') || null, onDismiss: mgrRenameCancel });
    var inp = $('mgrRenameInput');
    if (inp) {
      inp.addEventListener('keydown', function (e) {
        if (e.key === 'Enter') { e.preventDefault(); mgrRenameSave(); }
      });
      try { inp.select(); } catch (e) {}
    }
  }
  function mgrRenameCancel() {
    mgrRenamePath = '';
    closeModal();
    showManager($('btnManager'));
  }
  function mgrRenameSave() {
    var inp = $('mgrRenameInput');
    var path = mgrRenamePath;
    if (!inp || !path) return;
    var raw = inp.value.replace(/\s+/g, ' ').trim();
    var err = $('mgrRenameErr');
    if (!raw) {
      if (err) { err.textContent = t('mgrTitleEmpty'); err.classList.remove('hidden'); }
      try { inp.focus(); } catch (e) {}
      return;
    }
    var idx = mgrFind(path);
    if (idx >= 0) { mgrItems[idx].title = raw.slice(0, 120); mgrSave(); }
    mgrRenamePath = '';
    closeModal();
    showManager($('btnManager'));
    mgrFocusRow(path, 'dots');
    toast(t('mgrRenamed'), 'ok');
  }

  function mgrAddCurrent() {
    if (S.busy) return;
    if (S.kind !== 'archive' || !S.path) { toast(t('mgrAddDisabled'), 'info'); return; }
    var path = mgrCleanPath(S.path);
    var res = mgrUpsert(path, { touchOpened: true });
    if (!res) return;
    if (res.full) { toast(t('mgrMaxReached', { n: MGR_MAX }), 'err'); return; }
    toast(t(res.isNew ? 'mgrAddedOk' : 'mgrUpdated'), 'ok');
    mgrFocusRow(path, 'dots');
  }

  function mgrOpenArchive(path) {
    if (S.busy) return;
    mgrCloseMenu(false);
    closeModal();
    mgrPendingUnpack = '';
    var pw = mgrGetPassword(path);
    openPath(path, pw || undefined);
  }

  function mgrExtract(path) {
    if (S.busy) return;
    mgrCloseMenu(false);
    closeModal();
    if (S.kind === 'archive' && S.path === path && !isLockedCode()) {
      if (!mgrFocusUnpack()) toast(t('mgrUnpackBlocked'), 'err');
      return;
    }
    mgrPendingUnpack = path;
    var pw = mgrGetPassword(path);
    openPath(path, pw || undefined);
  }

  function mgrFocusUnpack() {
    if (S.kind !== 'archive') return false;
    if (isLockedCode() || !S.av || !S.av.permitted) return false;
    var panel = $('unpackPanel');
    if (panel && panel.scrollIntoView) {
      var smooth = !(window.matchMedia && window.matchMedia('(prefers-reduced-motion: reduce)').matches);
      try { panel.scrollIntoView({ behavior: smooth ? 'smooth' : 'auto', block: 'center' }); } catch (e) { try { panel.scrollIntoView(true); } catch (e2) {} }
    }
    var dest = $('unpackDest');
    if (dest) {
      try { dest.focus({ preventScroll: true }); } catch (e3) { try { dest.focus(); } catch (e4) {} }
      try { dest.select(); } catch (e5) {}
    }
    toast(t('mgrUnpackReady'), 'ok');
    return true;
  }

  function mgrAfterOpen(realPath) {
    if (!mgrPendingUnpack) return;
    realPath = mgrCleanPath(realPath);
    if (mgrPendingUnpack !== realPath) { mgrPendingUnpack = ''; return; }
    if (isLockedCode()) return;
    mgrPendingUnpack = '';
    if (!mgrFocusUnpack()) toast(t('mgrUnpackBlocked'), 'err');
  }

  function mgrMenuAction(act) {
    var path = mgrMenuPath, btn = mgrMenuBtn;
    if (!path) return;
    if (act === 'open') { mgrOpenArchive(path); return; }
    if (act === 'unpack') { mgrExtract(path); return; }
    if (act === 'copy') { mgrCloseMenu(false); mgrCopyPath(path, btn); return; }
    if (act === 'rename') { mgrCloseMenu(false); mgrRenameStart(path); return; }
    if (act === 'pass') { mgrCloseMenu(false); mgrFocusPass(path); return; }
    if (act === 'remove') { mgrCloseMenu(false); mgrRemove(path, btn); return; }
  }

  /* ---------------- Global events ---------------- */
  $('modalX').addEventListener('click', dismissModal);
  $('modal').addEventListener('mousedown', function (e) { if (e.target === $('modal')) dismissModal(); });

  document.addEventListener('keydown', function (e) {
    var modal = $('modal');
    if (!modal) return;
    var modalOpen = !modal.classList.contains('hidden');
    var key = e.key || '';
    if (modalOpen) {
      if (key === 'Escape') { e.preventDefault(); dismissModal(); return; }
      if (key === 'Tab') {
        var card = modal.querySelector('.modal-card');
        if (!card) return;
        var f = focusableIn(card);
        if (!f.length) { e.preventDefault(); card.focus(); return; }
        var first = f[0], last = f[f.length - 1];
        var active = document.activeElement;
        if (e.shiftKey) {
          if (active === first || active === card || !card.contains(active)) { e.preventDefault(); last.focus(); }
        } else {
          if (active === last || active === card || !card.contains(active)) { e.preventDefault(); first.focus(); }
        }
      }
      return;
    }
    if (S.busy) {
      if (key === 'Escape' && currentRun && currentRun.ctrl && !currentRun.cancelled) { e.preventDefault(); cancelRun(); return; }
      if (key === 'Tab') {
        e.preventDefault();
        var cb = $('busyCancel');
        if (cb && !cb.classList.contains('hidden') && !cb.disabled) cb.focus(); else $('busy').focus();
      }
      return;
    }
    if (e.defaultPrevented) return;
    var ctrl = e.ctrlKey || e.metaKey;
    var code = e.code || '';
    var tag = e.target && e.target.tagName ? e.target.tagName.toLowerCase() : '';
    var typing = tag === 'input' || tag === 'textarea' || tag === 'select' || !!(e.target && e.target.isContentEditable);
    if (!typing) {
      if (key === 'F5' && !ctrl && !e.altKey) { e.preventDefault(); refreshView(); return; }
      if (e.altKey && (key === 'ArrowUp' || key === 'ArrowLeft')) { e.preventDefault(); goUp(); return; }
    }
    if (ctrl && !e.altKey) {
      if (code === 'KeyL' || key === 'l' || key === 'L' || key === 'д' || key === 'Д') { e.preventDefault(); var pi = $('pathInput'); if (pi) { pi.focus(); pi.select(); } return; }
      if (!typing) {
        if (code === 'KeyO' || key === 'o' || key === 'O' || key === 'щ' || key === 'Щ') { e.preventDefault(); openBrowser({ mode: 'file', title: t('browserOpen'), start: browserStart(), opener: $('btnOpen'), onPick: function (p) { openPath(p); } }); return; }
        if (code === 'KeyP' || key === 'p' || key === 'P' || key === 'з' || key === 'З') { e.preventDefault(); triggerPack(); return; }
        if (code === 'KeyF' || key === 'f' || key === 'F' || key === 'а' || key === 'А') { e.preventDefault(); focusFilter(); return; }
      }
    }
    if (key === 'Escape' && !typing) {
      if (filterActive()) { e.preventDefault(); clearFilter(true); return; }
      clearListSelection();
    }
  });

  function browserStart() {
    if (!S.path) return S.home || '/';
    if (S.kind === 'dir') return S.path;
    return dirname(S.path);
  }

  /* ---------------- Wiring ---------------- */
  $('btnOpen').addEventListener('click', function () {
    if (S.busy) return;
    openBrowser({ mode: 'file', title: t('browserOpen'), start: browserStart(), opener: this, onPick: function (p) { openPath(p); } });
  });
  $('btnGo').addEventListener('click', function () { openPath($('pathInput').value); });
  $('pathInput').addEventListener('keydown', function (e) {
    if (e.key === 'Enter') { e.preventDefault(); openPath(this.value); }
    else if (e.key === 'Escape') { e.preventDefault(); this.value = S.path || ''; this.blur(); }
  });
  $('btnUp').addEventListener('click', goUp);
  $('btnRefresh').addEventListener('click', refreshView);
  $('btnReport').addEventListener('click', function () { showReport(undefined, this); });
  $('btnUnlock').addEventListener('click', function () {
    if (S.busy || S.kind !== 'archive') return;
    unlockArchive(S.path, { opener: this });
  });
  $('btnSettings').addEventListener('click', function () { if (!S.busy) showSettings(this); });
  $('btnQuit').addEventListener('click', function () { if (!S.busy) quitApp(this); });
  $('btnKeys').addEventListener('click', function () { if (!S.busy) showShortcutsModal(this); });
  $('btnManager').addEventListener('click', function () { if (!S.busy) showManager(this); });
  (function () {
    var body = $('modalBody'), menu = $('mgrMenu');
    if (body) {
      body.addEventListener('click', function (e) {
        var tgt = e.target && e.target.closest ? e.target.closest('[data-mgr-menu],[data-mgr-eye],[data-mgr-clear],[data-mgr-act]') : null;
        if (!tgt || !body.contains(tgt)) return;
        var row, inp;
        if (tgt.hasAttribute('data-mgr-menu')) {
          row = tgt.closest('.mgr-item');
          if (row) mgrOpenMenu(row.getAttribute('data-path'), tgt);
          return;
        }
        if (tgt.hasAttribute('data-mgr-eye')) {
          row = tgt.closest('.mgr-item');
          inp = row ? row.querySelector('[data-mgr-pw]') : null;
          if (!inp) return;
          inp.type = inp.type === 'password' ? 'text' : 'password';
          mgrSyncRowPw(row);
          try { inp.focus({ preventScroll: true }); var n = inp.value.length; if (inp.setSelectionRange) inp.setSelectionRange(n, n); } catch (err) { try { inp.focus(); } catch (err2) {} }
          return;
        }
        if (tgt.hasAttribute('data-mgr-clear')) {
          row = tgt.closest('.mgr-item');
          inp = row ? row.querySelector('[data-mgr-pw]') : null;
          if (!row || !inp) return;
          inp.value = '';
          inp.type = 'password';
          archivePw.delete(row.getAttribute('data-path'));
          mgrSyncRowPw(row);
          try { inp.focus(); } catch (err3) {}
          return;
        }
        if (tgt.getAttribute('data-mgr-act') === 'addcur') mgrAddCurrent();
      });
      body.addEventListener('input', function (e) {
        var inp = e.target && e.target.closest ? e.target.closest('[data-mgr-pw]') : null;
        if (!inp || !body.contains(inp)) return;
        var row = inp.closest('.mgr-item');
        if (!row) return;
        var path = row.getAttribute('data-path');
        if (inp.value) archivePw.set(path, inp.value); else archivePw.delete(path);
        mgrSyncRowPw(row);
      });
    }
    if (menu) {
      menu.addEventListener('click', function (e) {
        var b = e.target && e.target.closest ? e.target.closest('[data-mgr-act]') : null;
        if (b) mgrMenuAction(b.getAttribute('data-mgr-act'));
      });
      menu.addEventListener('keydown', function (e) {
        var key = e.key || '';
        if (key !== 'ArrowDown' && key !== 'ArrowUp' && key !== 'Home' && key !== 'End') return;
        var items = menu.querySelectorAll('.mgr-mi');
        if (!items.length) return;
        e.preventDefault();
        var cur = -1, i;
        for (i = 0; i < items.length; i++) if (items[i] === document.activeElement) { cur = i; break; }
        var next = cur;
        if (key === 'ArrowDown') next = (cur + 1) % items.length;
        else if (key === 'ArrowUp') next = (cur - 1 + items.length) % items.length;
        else if (key === 'Home') next = 0;
        else next = items.length - 1;
        try { items[next].focus(); } catch (err) {}
      });
    }
    document.addEventListener('keydown', function (e) {
      var m = $('mgrMenu');
      if (!m || m.classList.contains('hidden')) return;
      var key = e.key || '';
      if (key === 'Escape') { e.preventDefault(); e.stopPropagation(); mgrCloseMenu(true); }
      else if (key === 'Tab') { mgrCloseMenu(true); }
    }, true);
    function mgrOutside(e) {
      var m = $('mgrMenu');
      if (!m || m.classList.contains('hidden')) return;
      var tgt = e.target;
      if (tgt && tgt.closest) {
        if (tgt.closest('#mgrMenu')) return;
        if (mgrMenuBtn && (tgt === mgrMenuBtn || tgt.closest('[data-mgr-menu]') === mgrMenuBtn)) return;
      }
      mgrCloseMenu(false);
    }
    document.addEventListener('pointerdown', mgrOutside, true);
    document.addEventListener('click', mgrOutside, true);
    window.addEventListener('resize', function () { mgrCloseMenu(false); });
    document.addEventListener('scroll', function (e) {
      if (e.target && e.target.id === 'mgrMenu') return;
      var m = $('mgrMenu');
      if (m && !m.classList.contains('hidden')) mgrCloseMenu(false);
    }, true);
  })();
  $('activityClear').addEventListener('click', function () {
    if (S.busy) return;
    S.activity = [];
    saveActivity();
    renderActivity();
  });
  $('busyCancel').addEventListener('click', cancelRun);
  $('busy').addEventListener('keydown', function (e) {
    if (e.key === 'Escape' && currentRun && currentRun.ctrl && !currentRun.cancelled) { e.preventDefault(); e.stopPropagation(); cancelRun(); }
  });
  $('listAlertX').addEventListener('click', clearListAlert);
  $('btnCopyPath').addEventListener('click', function () {
    if (!S.path) { toast(t('errEmpty'), 'err'); return; }
    var p = S.path;
    copyText(p).then(function (ok) { toast(ok ? t('copiedPath') : t('copyFail'), ok ? 'ok' : 'err'); });
  });

  var settingsReqSeq = 0, langReqSeq = 0;
  $('lang').addEventListener('change', function () {
    var sel = this, lang = sel.value, prev = S.lang;
    if (S.busy || sel.disabled) { sel.value = prev; return; }
    if (lang === prev) return;
    var seq = ++langReqSeq;
    sel.disabled = true;
    api('/api/settings', { language: lang, cpu: settingCpu(S.settings), memory_mib: settingMem(S.settings) }).then(function (j) {
      if (seq !== langReqSeq) return;
      sel.disabled = false;
      S.settings = j.settings || S.settings;
      S.lang = (j.settings && j.settings.language) || lang;
      renderAll();
    }).catch(function (e) {
      if (seq !== langReqSeq) return;
      sel.disabled = false;
      if (S.lang === prev) sel.value = prev;
      toast(apiErr(e), 'err');
    });
  });

  document.querySelectorAll('.tbl thead th').forEach(function (th) {
    th.addEventListener('click', function () { if (!S.busy) sortFromTh(th); });
    th.addEventListener('keydown', function (e) {
      if (e.key === 'Enter' || e.key === ' ') { e.preventDefault(); if (!S.busy) sortFromTh(th); }
    });
  });

  $('filterInput').addEventListener('input', function () {
    S.filter = this.value;
    S.rowLimit = ROW_STEP;
    var fc = $('filterClear');
    if (fc) fc.classList.toggle('hidden', !this.value.length);
    renderTable();
  });
  $('filterInput').addEventListener('keydown', function (e) {
    if (e.key === 'Escape') {
      e.preventDefault();
      e.stopPropagation();
      if (this.value) clearFilter(true);
      else this.blur();
    }
  });
  $('filterClear').addEventListener('click', function () { clearFilter(true); });

  $('tableWrap').addEventListener('keydown', function (e) {
    if (S.busy || e.defaultPrevented) return;
    var modal = $('modal');
    if (modal && !modal.classList.contains('hidden')) return;
    if (e.target && e.target.closest && e.target.closest('thead,button,a')) return;
    var rows = filteredRows(sortedRows());
    if (!rows.length) return;
    var idx = selectedRowIndex(rows);
    var key = e.key;
    if (key === 'ArrowDown' || key === 'ArrowUp' || key === 'Home' || key === 'End') {
      e.preventDefault();
      var next = idx;
      if (key === 'ArrowDown') next = idx < 0 ? 0 : Math.min(rows.length - 1, idx + 1);
      else if (key === 'ArrowUp') next = idx < 0 ? 0 : Math.max(0, idx - 1);
      else if (key === 'Home') next = 0;
      else {
        // End jumps to the last rendered row; pressing it again loads the next chunk.
        if (rows.length > S.rowLimit) {
          if (idx >= S.rowLimit - 1) S.rowLimit = Math.min(rows.length, S.rowLimit + ROW_STEP);
          next = Math.min(rows.length, S.rowLimit) - 1;
        } else {
          next = rows.length - 1;
        }
      }
      if (next >= S.rowLimit) S.rowLimit = Math.min(rows.length, S.rowLimit + ROW_STEP);
      S.sel = new Set([rows[next].key]);
      renderTable();
      renderActions();
      var tr = $('rows').children[next];
      if (tr && tr.scrollIntoView) { try { tr.scrollIntoView({ block: 'nearest' }); } catch (e2) {} }
      return;
    }
    if (key === 'Enter') {
      if (idx >= 0) { e.preventDefault(); activateRow(rows[idx]); }
      return;
    }
    if (key === 'Backspace') {
      if (S.kind !== '') { e.preventDefault(); goUp(); }
      return;
    }
    if ((e.ctrlKey || e.metaKey) && (e.code === 'KeyA' || key === 'a' || key === 'A' || key === 'ф' || key === 'Ф')) {
      e.preventDefault();
      S.sel = new Set(rows.map(function (r) { return r.key; }));
      renderTable();
      renderActions();
      return;
    }
    if (key === 'Escape' && S.sel.size) {
      e.preventDefault();
      clearListSelection();
    }
  });

  $('crumbs').addEventListener('click', function (e) {
    if (S.busy) return;
    var b = e.target.closest('[data-dir]');
    if (b) { openDir(b.getAttribute('data-dir')); return; }
    var p = e.target.closest('[data-prefix]');
    if (p) setArchivePrefix(p.getAttribute('data-prefix'));
  });

  $('rows').addEventListener('click', function (e) {
    if (S.busy) return;
    var more = e.target.closest ? e.target.closest('[data-more]') : null;
    if (more) {
      S.rowLimit += ROW_STEP;
      renderTable();
      var mb = $('rows').querySelector('[data-more]');
      if (mb) { try { mb.focus(); } catch (e2) {} } else focusTable();
      return;
    }
    var tr = e.target.closest('tr[data-key]');
    if (!tr) return;
    var key = tr.getAttribute('data-key');
    if (e.ctrlKey || e.metaKey) { if (S.sel.has(key)) S.sel.delete(key); else S.sel.add(key); }
    else { S.sel = new Set([key]); }
    focusTable();
    renderTable();
    renderActions();
  });
  $('rows').addEventListener('dblclick', function (e) {
    if (S.busy) return;
    if (e.target.closest && e.target.closest('[data-more]')) return;
    var tr = e.target.closest('tr[data-key]');
    if (!tr) return;
    var key = tr.getAttribute('data-key');
    var rows = sortedRows();
    var row = null;
    for (var i = 0; i < rows.length; i++) if (rows[i].key === key) { row = rows[i]; break; }
    activateRow(row);
  });

  function syncFaw4Opts() {
    var val = $('format').value;
    var f4on = val.indexOf('faw4') === 0;
    var on = f4on || val === 'faw5';
    var els = document.querySelectorAll('.faw4-opt');
    for (var i = 0; i < els.length; i++) els[i].classList.toggle('hidden', !on);
    var f4f = document.querySelectorAll('.faw4-field');
    for (var j = 0; j < f4f.length; j++) f4f[j].classList.toggle('hidden', !on);
    var only = $('faw4Only');
    if (only) only.classList.toggle('hidden', on);
    var box = $('faw4Box');
    if (box) {
      var title = box.querySelector('[data-i18n="faw4BoxTitle"]');
      if (title) {
        title.setAttribute('data-i18n', val === 'faw5' ? 'faw5BoxTitle' : 'faw4BoxTitle');
        title.textContent = t(val === 'faw5' ? 'faw5BoxTitle' : 'faw4BoxTitle');
      }
    }
  }
  $('format').addEventListener('change', function () {
    syncFaw4Opts();
    if (!S.outTouched) $('packOut').value = defaultOutput();
    savePrefs();
    renderActions();
  });
  $('level').addEventListener('change', savePrefs);
  $('packRecovery').addEventListener('change', function () { savePrefs(); refreshPackUI(); });
  $('packVolume').addEventListener('input', function () { savePrefs(); refreshPackUI(); });
  $('packOut').addEventListener('input', function () { S.outTouched = true; refreshPackUI(); });
  $('packOutBrowse').addEventListener('click', function () {
    if (S.busy) return;
    var cur = $('packOut').value.trim();
    var name = basename(cur || defaultOutput());
    var dir = cur ? dirname(cur) : dirname(defaultOutput());
    openBrowser({ mode: 'save', title: t('browserSave') + ' — ' + name, start: dir, name: name, opener: this, onPick: function (p) {
      $('packOut').value = p;
      S.outTouched = true;
      refreshPackUI();
    } });
  });
  $('btnPack').addEventListener('click', function () { confirmPack(this); });
  $('unpackDest').addEventListener('input', function () { S.unpackInit = true; });
  $('unpackBrowse').addEventListener('click', function () {
    if (S.busy) return;
    var cur = $('unpackDest').value.trim();
    openBrowser({ mode: 'dir', title: t('browserUnpack'), start: cur ? dirname(cur) : dirname(S.path), opener: this, onPick: function (parent) {
      var want = basename(cur || suggestUnpackName());
      $('unpackDest').value = joinPath(parent, want);
      S.unpackInit = true;
    } });
  });
  $('btnEditArchive').addEventListener('click', function () { if (!S.busy) showArchiveEditor(this); });
  $('btnUnpack').addEventListener('click', function () { doUnpack(null); });
  $('btnUnpackSel').addEventListener('click', function () {
    var ch = selectedChoices(sortedRows());
    if (!ch.length) { toast(t('noSel'), 'err'); return; }
    doUnpack(ch);
  });

  /* ---------------- Init ---------------- */
  loadPrefs();
  loadActivity();
  mgrLoad();
  syncFaw4Opts();
  setupPwField('packPassword', refreshPackUI);
  setupPwField('unpackPassword');

  api('/api/state').then(function (j) {
    S.version = j.version || ''; S.lang = j.language || 'RU'; S.settings = j.settings || {}; S.home = j.home || '/';
    renderAll();
    if (j.weak_offer) setTimeout(showWeakOffer, 500);
    if (START_PATH) { var sp = START_PATH; START_PATH = ''; openPath(sp); }
    api('/api/update-check?startup=1', {}).then(function (u) {
      if (!u || !u.prompt || !u.available) return;
      var modal = $('modal');
      if (modal && modal.classList.contains('hidden') && !S.busy) showUpdatePrompt(u.label, u.url, !!u.can_install);
      else queuedUpdate = { label: u.label, url: u.url, canInstall: !!u.can_install };
    }).catch(function () {});
  }).catch(function (e) {
    document.body.innerHTML = '<div class="fatal" role="alert"><div class="fatal-card"><div class="fatal-ico" aria-hidden="true"><svg class="ico big" viewBox="0 0 24 24"><path d="M12 3.5l9.5 16.5h-19z" fill="currentColor"/><path d="M12 9.5v5" fill="none" stroke="#fff" stroke-width="2" stroke-linecap="round"/><circle cx="12" cy="17.2" r="1.2" fill="#fff"/></svg></div><div class="fatal-title">' + esc(t('fatalTitle')) + '</div><div class="fatal-msg">' + esc(e && e.message ? e.message : String(e)) + '</div></div></div>';
  });
})();
