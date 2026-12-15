# Лицензии сторонних компонентов ChaMi VPN для Android

Сведения ниже относятся к Android 0.8.3. Авторские права на сторонние компоненты сохраняются за их правообладателями. Тексты лицензий находятся в папке [licenses](licenses/).

[Все выпуски, исходники и лицензии](core/README.md)

## Ядро и обвязка Android

- **Xray-core** — Mozilla Public License 2.0 ([текст](licenses/MPL-2.0.txt)). ChaMi VPN включает изменённую версию ядра из публичного форка. [Исходный проект](https://github.com/XTLS/Xray-core) · [Исходный код ядра для 0.8.3, коммит `7e2e4076f19a`](https://github.com/chami-vpn/chami-core/tree/7e2e4076f19a286cfdb769bed15f46501dec7b10).
- **AndroidLibXrayLite** — GNU Lesser General Public License v3.0. Изменённая обвязка на основе AndroidLibXrayLite входит в APK в составе `libgojni.so`. [Исходники обвязки](core/0.8.3/android/native/) · [Скрипты сборки](core/0.8.3/tools/) · [Инструкция по перепаковке APK 0.8.3](core/0.8.3/). [Исходный проект](https://github.com/2dust/AndroidLibXrayLite/tree/2ffe5f794a32ba15b122e177b5acffc6f11c4959) · [LGPL‑3.0](licenses/LGPL-3.0.txt) · [GPL‑3.0](licenses/GPL-3.0.txt).
- **Go**, © The Go Authors — стандартная библиотека и среда выполнения Go 1.27.5. [Лицензионное уведомление Go](licenses/Go-BSD-3-Clause.txt). [Лицензии общих зависимостей Go-обвязки](core/0.8.3/Go-dependency-notices.txt). Для Xray-core в 0.8.3 используйте [лицензию версии из APK](https://github.com/chami-vpn/chami-core/blob/7e2e4076f19a286cfdb769bed15f46501dec7b10/LICENSE).

## Данные маршрутизации

**Loyalsoldier/v2ray-rules-dat** — проект распространяется по [GPL‑3.0](licenses/GPL-3.0.txt). Файлы `geoip.dat` и `geosite.dat` взяты из выпуска [`202612102204`](https://github.com/Loyalsoldier/v2ray-rules-dat/releases/tag/202612102204). Скрипты сборки и сведения об источниках данных доступны в [дереве соответствующего коммита](https://github.com/Loyalsoldier/v2ray-rules-dat/tree/9a1fbf47e0a1f673eac87ebe90178db5ecd7d21c). GeoIP включает данные GeoLite2, созданные [MaxMind](https://www.maxmind.com/). Сведения о генерации GeoIP доступны в [Loyalsoldier/geoip](https://github.com/Loyalsoldier/geoip).

## Библиотеки Android и изображения

- Библиотеки AndroidX, Jetpack Compose, CameraX и другие зависимости перечислены в [списке артефактов релизной сборки](licenses/Android-runtime-dependencies.md). Сопроводительные файлы собраны в [Android-dependency-notices.txt](licenses/Android-dependency-notices.txt). [Текст Apache License 2.0](licenses/Apache-2.0.txt).
- Большинство круглых флагов основано на квадратных изображениях из [Flag Icons](https://github.com/lipis/flag-icons/tree/4612960fd030e9e37648ec0f0cd19a663e27831e/flags/1x1), которые распространяются по [лицензии MIT](licenses/Flag-Icons-MIT.txt). Некоторые варианты сохранены из прежнего набора ChaMi на основе [Flagpedia.net](https://flagpedia.net/download) через [FlagCDN](https://flagcdn.com/). Флаги Сейшельских Островов, Тонги и США перерисованы для круглого формата.
