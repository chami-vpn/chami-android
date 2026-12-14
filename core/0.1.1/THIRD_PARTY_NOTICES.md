# Лицензии ChaMi VPN для Android 0.1.1

[Выпуск 0.1.1](https://github.com/chami-vpn/chami-android/releases/tag/v0.1.1) · [Обвязка и сборка](README.md) · [Все версии](../README.md)

## Ядро и обвязка Android

- **Xray-core** — Mozilla Public License 2.0 ([текст](../../licenses/MPL-2.0.txt)). ChaMi VPN включает изменённую версию ядра из публичного форка. [Исходный проект](https://github.com/XTLS/Xray-core) · [Исходный код ядра для 0.1.1, коммит `5a1cd6f76c2e`](https://github.com/chami-vpn/chami-core/tree/5a1cd6f76c2e1174d55111ce3ed1acbe336bf104).
- **AndroidLibXrayLite** — GNU Lesser General Public License v3.0. Изменённая обвязка на основе AndroidLibXrayLite входит в APK в составе `libgojni.so`. [Исходники обвязки](android/native/) · [Скрипты сборки](tools/) · [Инструкция по перепаковке APK 0.1.1](README.md). [Исходный проект](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959) · [LGPL‑3.0](../../licenses/LGPL-3.0.txt) · [GPL‑3.0](../../licenses/GPL-3.0.txt).
- **Go**, © The Go Authors — стандартная библиотека и среда выполнения Go 1.27.4. [Лицензионное уведомление Go](../../licenses/Go-BSD-3-Clause.txt). [Лицензии общих зависимостей Go-обвязки](Go-dependency-notices.txt). Для Xray-core в 0.1.1 используйте [лицензию версии из APK](https://github.com/chami-vpn/chami-core/blob/5a1cd6f76c2e1174d55111ce3ed1acbe336bf104/LICENSE).

## Данные маршрутизации

**Loyalsoldier/v2ray-rules-dat** — проект распространяется по [GPL‑3.0](../../licenses/GPL-3.0.txt). Файлы `geoip.dat` и `geosite.dat` взяты из выпуска [`202611222203`](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202611222203). Скрипты сборки и сведения об источниках данных доступны в [дереве соответствующего коммита](https://github.com/Loyalsoldier/v2ray-rules-dat/tree/9a1fbf47e0a1f673eac87ebe90178db5ecd7d21c). GeoIP включает данные GeoLite2, созданные [MaxMind](https://www.maxmind.com/). Сведения о генерации GeoIP доступны в [Loyalsoldier/geoip](https://github.com/Loyalsoldier/geoip).

## Библиотеки Android и изображения

- Библиотеки AndroidX, Jetpack Compose, CameraX и другие зависимости перечислены в [списке артефактов релизной сборки](../../licenses/Android-runtime-dependencies-archive.md). Сопроводительные файлы собраны в [Android-dependency-notices-archive.txt](../../licenses/Android-dependency-notices-archive.txt). [Текст Apache License 2.0](../../licenses/Apache-2.0.txt).
- Изображения флагов предоставлены [Flagpedia.net](https://flagpedia.net/download) через [FlagCDN](https://flagcdn.com/).
