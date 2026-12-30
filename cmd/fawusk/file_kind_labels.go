package main

func fileKindCaption(kind string) string {
	labels := map[string]string{"folder": tr("Папка"), "archive": tr("Архив"), "video": tr("Видео"), "audio": tr("Аудио"), "image": tr("Изображение"), "pdf": "PDF", "application": tr("Приложение"), "code": tr("Сценарий / код"), "spreadsheet": tr("Таблица"), "presentation": tr("Презентация"), "document": tr("Документ"), "text": tr("Текст"), "font": tr("Шрифт"), "data": tr("Данные"), "file": tr("Файл")}
	if caption, ok := labels[kind]; ok {
		return caption
	}
	return tr("Файл")
}
