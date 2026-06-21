import { defineStore } from 'pinia'
import { getOverViewInfo } from '@/api/overView/cardInfo.js'

export const useOverViewInfoStore = defineStore('overViewInfo', {
    state: () => ({
        overViewInfo: [],
    }),
    actions: {
        //获取概览信息
        async fetchOverViewInfo() {
            const info = await getOverViewInfo()
            this.overViewInfo = info.data.data || {}
        }
    }
})

