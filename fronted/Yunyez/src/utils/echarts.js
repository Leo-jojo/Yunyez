/**
 * ECharts 按需引入封装
 *
 * 策略：只引入项目实际使用的图表类型和组件，利用 tree-shaking 减小打包体积。
 * 新增图表时只需在此文件补充对应模块即可，所有图表组件统一引用此文件。
 *
 * 使用方式：
 *   import echarts from "@/utils/echarts";
 *   const chart = echarts.init(dom);
 *   chart.setOption({ ... });
 *
 * 
 */

import * as echarts from "echarts/core";

// ==================== 图表类型 ====================
// 后缀均为 Chart，按项目需要渐进引入
import { BarChart } from "echarts/charts"; // 柱状图
import { LineChart } from "echarts/charts"; // 折线图
import { PieChart } from "echarts/charts"; // 饼图
import { MapChart } from "echarts/charts"; // 地图

// ==================== 组件 ====================
// 后缀均为 Component
import {
    TitleComponent, // 标题
    TooltipComponent, // 提示框（鼠标悬浮信息）
    GridComponent, // 直角坐标系（xAxis / yAxis 依赖）
    LegendComponent, // 图例
    DatasetComponent, // 数据集
    TransformComponent, // 内置数据转换器（filter / sort 等）
    ToolboxComponent, // 工具栏（保存图片、数据视图等）
    DataZoomComponent, // 区域缩放 / 滚动条缩放
    GeoComponent, // 地理坐标系（地图渲染依赖）
    VisualMapComponent, // 视觉映射（地图颜色渐变条）
} from "echarts/components";

// ==================== 特性 ====================
import { LabelLayout, UniversalTransition } from "echarts/features";

// ==================== 渲染器 ====================
// CanvasRenderer 或 SVGRenderer 二者必选其一
import { CanvasRenderer } from "echarts/renderers";

// ==================== 注册 ====================
echarts.use([
    // 图表
    BarChart,
    LineChart,
    PieChart,
    MapChart,

    // 组件
    TitleComponent,
    TooltipComponent,
    GridComponent,
    LegendComponent,
    DatasetComponent,
    TransformComponent,
    ToolboxComponent,
    DataZoomComponent,
    GeoComponent,
    VisualMapComponent,

    // 特性
    LabelLayout,
    UniversalTransition,

    // 渲染器
    CanvasRenderer,
]);

export default echarts;
