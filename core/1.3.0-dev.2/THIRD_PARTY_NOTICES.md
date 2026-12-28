# Лицензии ChaMi VPN для Android 1.3.0-dev.2

[Выпуск 1.3.0-dev.2](https://github.com/chami-vpn/chami-android/releases/tag/v1.3.0-dev.2) · [Обвязка и сборка](README.md) · [Все версии](../README.md)

## Ядро и обвязка Android

- **Xray-core** — Mozilla Public License 2.0 ([текст](../../licenses/MPL-2.0.txt)). ChaMi VPN включает изменённую версию ядра из публичного форка. [Исходный проект](https://github.com/XTLS/Xray-core) · [Исходный код ядра для 1.3.0-dev.2, коммит `2e29d58f77ae`](https://github.com/chami-vpn/chami-core/tree/2e29d58f77ae1af03e0ec79947baaadd9ee14073).
- **AndroidLibXrayLite** — GNU Lesser General Public License v3.0. Изменённая обвязка на основе AndroidLibXrayLite входит в APK в составе `libgojni.so`. [Исходники обвязки](android/native/) · [Скрипты сборки](tools/) · [Инструкция по перепаковке APK 1.3.0-dev.2](README.md). [Исходный проект](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959) · [LGPL‑3.0](../../licenses/LGPL-3.0.txt) · [GPL‑3.0](../../licenses/GPL-3.0.txt).
- **Go**, © The Go Authors — стандартная библиотека и среда выполнения Go 1.27.5. [Лицензионное уведомление Go](../../licenses/Go-BSD-3-Clause.txt). [Лицензии общих зависимостей Go-обвязки](Go-dependency-notices.txt). Для Xray-core в 1.3.0-dev.2 используйте [лицензию версии из APK](https://github.com/chami-vpn/chami-core/blob/2e29d58f77ae1af03e0ec79947baaadd9ee14073/LICENSE).

## Данные маршрутизации

**Loyalsoldier/v2ray-rules-dat** — проект распространяется по [GPL‑3.0](../../licenses/GPL-3.0.txt). Файлы `geoip.dat` и `geosite.dat` взяты из выпуска [`202612252203`](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202612252203). Скрипты сборки и сведения об источниках данных доступны в [дереве соответствующего коммита](https://github.com/Loyalsoldier/v2ray-rules-dat/tree/b50a6a4e51d2b65e3630bed7b3d8b91427447180). GeoIP включает данные GeoLite2, созданные [MaxMind](https://www.maxmind.com/). Сведения о генерации GeoIP доступны в [Loyalsoldier/geoip](https://github.com/Loyalsoldier/geoip).

## Библиотеки Android и изображения

- Библиотеки AndroidX, Jetpack Compose, CameraX и другие зависимости перечислены в [списке артефактов релизной сборки](../../licenses/Android-runtime-dependencies.md). Сопроводительные файлы собраны в [Android-dependency-notices.txt](../../licenses/Android-dependency-notices.txt). [Текст Apache License 2.0](../../licenses/Apache-2.0.txt).
- Большинство круглых флагов основано на квадратных изображениях из [Flag Icons](https://github.com/lipis/flag-icons/tree/4612960fd030e9e37648ec0f0cd19a663e27831e/flags/1x1), которые распространяются по [лицензии MIT](../../licenses/Flag-Icons-MIT.txt). Некоторые варианты сохранены из прежнего набора ChaMi на основе [Flagpedia.net](https://flagpedia.net/download) через [FlagCDN](https://flagcdn.com/). Флаги Сейшельских Островов, Тонги и США перерисованы для круглого формата.
