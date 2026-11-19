# 应用标识

`logo.png` 是用户提供的原图。Windows ICO、macOS ICNS、安卓 `drawable-nodpi/app_icon.png` 及网页 `frontend/public/app-icon*.png` 都从这张图生成，只调整尺寸和容器格式。

Windows 构建器将图标写入 EXE 资源，NSIS 安装和卸载程序复用 ICO；macOS 包含 ICNS，窗口运行时与菜单栏复用内嵌 PNG；Linux 窗口、托盘及当前用户的桌面入口复用内嵌 PNG。网页页头、标签页和安卓 App 使用同一图案。
