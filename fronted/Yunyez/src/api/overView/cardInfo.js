// 查询设备列表
import request from '@/utils/request'

export function getOverViewInfo() {
    return request.get('/deviceData')
}