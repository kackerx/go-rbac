# PlantUML 使用指南

## 环境配置

### 已安装工具
- **Graphviz**: 版本 13.1.2 (用于渲染 dot 图表)
- **PlantUML**: 版本 1.2025.4 (最新版本)
- **OpenJDK**: 版本 24.0.2

### 安装路径
- PlantUML 命令: `/opt/homebrew/bin/plantuml`
- PlantUML JAR: `/opt/homebrew/Cellar/plantuml/1.2025.4/libexec/plantuml.jar`

## 使用方法

### 1. 命令行使用
```bash
# 在项目根目录执行
cd /Users/apple/k/proj/go-rbac/docs/puml

# 使用 plantuml 命令渲染
plantuml rbac.pu

# 或直接使用 java
java -jar /opt/homebrew/Cellar/plantuml/1.2025.4/libexec/plantuml.jar rbac.pu
```

### 2. VSCode 中使用
1. 安装 PlantUML 插件（jebbs.plantuml）
2. 插件已配置为使用系统安装的 PlantUML 1.2025.4
3. 在 `.pu` 文件中按 `Alt+D` 或右键选择 "Preview current PlantUML diagram"

### 3. 批量渲染
```bash
# 渲染所有 .pu 文件
plantuml *.pu
```

## 文件说明
- `rbac.pu`: PlantUML 示例文件，展示各种 UML 图表元素
- `rbac.png`: 渲染生成的 PNG 图像文件

## 故障排除

如果 VSCode 中仍然显示旧版本错误：
1. 重启 VSCode
2. 检查 PlantUML 插件是否正确配置
3. 确认配置中的 JAR 路径正确

## 配置说明

VSCode settings.json 中的相关配置：
```json
{
  "plantuml.jar": "/opt/homebrew/Cellar/plantuml/1.2025.4/libexec/plantuml.jar",
  "plantuml.render": "Local"
}
```


