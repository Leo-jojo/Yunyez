<template>
  <div class="device-page">
    <div class="page-header">
      <div class="header-info">
        <h2 class="page-title">设备管理</h2>
        <p class="page-desc">管理所有云也子 AI 机器人设备</p>
      </div>
      <button class="btn-primary" v-if="isCreate" @click="addDevice">
        <i
          class="iconfont icon-xianluomao"
          style="font-size: 16px; margin-right: 6px"
        ></i>
        添加设备
      </button>
    </div>

    <div class="content-card">
      <div class="search-bar" v-if="isQuery">
        <el-input
          v-model="input"
          placeholder="输入设备序列号搜索..."
          clearable
          @keyup.enter="handleSearch"
          @clear="handleSearch"
          class="search-input"
        >
          <template #prefix
            ><el-icon><Search /></el-icon
          ></template>
          <template #append>
            <el-button @click="handleSearch" class="search-btn">搜索</el-button>
          </template>
        </el-input>
      </div>

      <el-table
        :data="deviceList"
        style="width: 100%"
        :header-cell-class-name="headerCellClass"
        row-class-name="device-row"
      >
        <el-table-column prop="sn" label="设备序列号" min-width="200" />
        <el-table-column prop="deviceType" label="设备类型" width="140" />
        <el-table-column prop="vendorName" label="供应商" width="140" />
        <el-table-column prop="productModel" label="产品型号" width="140" />
        <el-table-column label="状态" width="120">
          <template #default="scope">
            <span
              class="status-badge"
              :class="scope.row.status === 'activated' ? 'active' : 'inactive'"
            >
              <span class="status-dot"></span>
              {{ scope.row.status === "activated" ? "已激活" : "未激活" }}
            </span>
          </template>
        </el-table-column>
        <el-table-column prop="createTime" label="注册时间" width="180">
          <template #default="scope">
            <span class="time-cell">{{
              formatDate(scope.row.createTime)
            }}</span>
          </template>
        </el-table-column>
        <el-table-column label="操作" width="260" fixed="right">
          <template #default="scope">
            <div class="action-btns">
              <el-button
                size="small"
                class="btn-edit"
                v-if="isUpdate"
                @click="editDevice(scope.row)"
                >编辑</el-button
              >
              <el-button
                size="small"
                class="btn-delete"
                v-if="isDelete"
                @click="handelDelDevice(scope.row.sn)"
                >删除</el-button
              >
              <el-button
                size="small"
                class="btn-voice"
                @click="handleVoiceCall(scope.row.sn)"
                >语音接入</el-button
              >
            </div>
          </template>
        </el-table-column>
      </el-table>

      <div class="pagination-wrap" v-if="total > 0">
        <el-pagination
          :current-page="currentPage"
          :page-size="pageSize"
          :total="total"
          :pager-count="7"
          layout="prev, pager, next, sizes"
          :page-sizes="[8, 16, 32, 64]"
          @current-change="handleCurrentChange"
          @size-change="handleSizeChange"
        />
      </div>
    </div>

    <HandleDevicePop
      :handleDeviceActions="handleDeviceActions"
      @update:moduleVisible="handleDeviceActions.moduleVisible = false"
    />
    <DeviceVoicePop
      :deviceVoiceVisible="deviceVoiceVisible"
      :deviceSn="deviceSn"
      @update:deviceVoiceVisible="deviceVoiceVisible = false"
    />
  </div>
</template>

<script setup>
import { ref, onMounted } from "vue";
import { Search } from "@element-plus/icons-vue";
import deviceStore from "@/store/deviceStore.js";
import { storeToRefs } from "pinia";
import dayjs from "dayjs";
import HandleDevicePop from "./assets/handleDevicePop.vue";
import usePermissions from "@/hooks/usePermissions.js";
import DeviceVoicePop from "./assets/deviceVoicePop.vue";

const handleDeviceActions = ref({
  moduleVisible: false,
  action: "",
  actionName: "",
});
const deviceVoiceVisible = ref(false);
const deviceSn = ref("");
const handleVoiceCall = (sn) => {
  deviceVoiceVisible.value = true;
  deviceSn.value = sn;
};

const isCreate = usePermissions("device:create");
const isDelete = usePermissions("device:delete");
const isUpdate = usePermissions("device:update");
const isQuery = usePermissions("device:query");

const UseDeviceStore = deviceStore();
const { deviceList } = storeToRefs(UseDeviceStore);
const currentPage = ref(1);
const pageSize = ref(8);
const total = ref(0);
const input = ref("");

const formatDate = (time) =>
  time ? dayjs(time).format("YYYY-MM-DD HH:mm:ss") : "-";
const headerCellClass = () => "table-header-cell";

const fetchData = async () => {
  const params = {
    pageNum: currentPage.value,
    pageSize: pageSize.value,
    sn: input.value || undefined,
  };
  await UseDeviceStore.fetchDeviceList(params);
  total.value = UseDeviceStore.total || 0;
};

const handleCurrentChange = (page) => {
  currentPage.value = page;
  fetchData();
};
const handleSizeChange = (size) => {
  pageSize.value = size;
  currentPage.value = 1;
  fetchData();
};
const handleSearch = () => {
  currentPage.value = 1;
  fetchData();
};

onMounted(() => {
  fetchData();
});

const addDevice = () => {
  Object.assign(handleDeviceActions.value, {
    moduleVisible: true,
    action: "add",
    actionName: "添加设备",
  });
};
const editDevice = (row) => {
  Object.assign(handleDeviceActions.value, {
    moduleVisible: true,
    action: "edit",
    deviceData: row,
    actionName: "编辑设备",
  });
};
async function handelDelDevice(sn) {
  await UseDeviceStore.delDevice({ sn });
  UseDeviceStore.fetchDeviceList({ pageNum: 1, pageSize: 8 });
}
</script>

<style scoped lang="scss">
.device-page {
  margin: 0 auto;
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.page-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
}

.page-title {
  font-family: "DM Serif Display", "Georgia", serif;
  font-size: 26px;
  font-weight: 400;
  font-style: italic;
  color: var(--text-primary);
  margin: 0;
}

.page-desc {
  font-size: 13px;
  color: var(--text-muted);
  margin: 4px 0 0;
}

.btn-primary {
  display: flex;
  align-items: center;
  padding: 10px 22px;
  background: linear-gradient(135deg, var(--accent-600), var(--accent-500));
  color: #fff;
  border: none;
  border-radius: var(--radius-md);
  font-size: 14px;
  font-weight: 600;
  cursor: pointer;
  letter-spacing: 0.02em;
  transition: all var(--duration-normal) var(--ease-out);
  box-shadow: 0 2px 12px var(--accent-glow);

  &:hover {
    background: linear-gradient(135deg, var(--accent-500), var(--accent-400));
    box-shadow: 0 4px 20px var(--accent-glow);
    transform: translateY(-1px);
  }
  &:active {
    transform: translateY(0);
  }
}

// ============ 卡片 ============
.content-card {
  background: var(--bg-elevated);
  border: 1px solid var(--border-subtle);
  border-radius: var(--radius-lg);
  padding: 24px;
  box-shadow: var(--shadow-sm);
}

.search-bar {
  margin-bottom: 20px;
  max-width: 460px;
}

.search-btn {
  height: 100%;
  border-radius: 0 var(--radius-sm) var(--radius-sm) 0 !important;
  background: linear-gradient(
    135deg,
    var(--accent-600),
    var(--accent-500)
  ) !important;
  border: none !important;
  color: #fff !important;
  font-weight: 600;
  padding: 0 20px !important;
  &:hover {
    background: linear-gradient(
      135deg,
      var(--accent-500),
      var(--accent-400)
    ) !important;
  }
}

// ============ 表格 ============
:deep(.table-header-cell) {
  background: var(--bg-deep) !important;
  color: var(--text-muted) !important;
  font-size: 11px !important;
  font-weight: 600 !important;
  text-transform: uppercase;
  letter-spacing: 0.06em;
}

:deep(.device-row) {
  transition: background var(--duration-fast);
  &:hover {
    background: var(--accent-50) !important;
  }
  td {
    border-bottom: 1px solid var(--border-subtle) !important;
  }
}

.status-badge {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  font-size: 12px;
  font-weight: 500;
  padding: 4px 12px;
  border-radius: var(--radius-full);

  &.active {
    background: var(--success-soft);
    color: var(--success);
    .status-dot {
      background: var(--success);
    }
  }
  &.inactive {
    background: rgba(0, 0, 0, 0.04);
    color: var(--text-muted);
    .status-dot {
      background: var(--text-muted);
    }
  }
}

.status-dot {
  width: 6px;
  height: 6px;
  border-radius: 50%;
}
.time-cell {
  font-size: 13px;
  color: var(--text-secondary);
  font-variant-numeric: tabular-nums;
}

.action-btns {
  display: flex;
  gap: 6px;
}

.btn-edit {
  background: rgba(99, 102, 241, 0.08) !important;
  border: none !important;
  color: #6366f1 !important;
  &:hover {
    background: rgba(99, 102, 241, 0.16) !important;
  }
}

.btn-delete {
  background: var(--danger-soft) !important;
  border: none !important;
  color: var(--danger) !important;
  &:hover {
    background: rgba(220, 38, 38, 0.16) !important;
  }
}

.btn-voice {
  background: var(--success-soft) !important;
  border: none !important;
  color: var(--success) !important;
  &:hover {
    background: rgba(5, 150, 105, 0.15) !important;
  }
}

.pagination-wrap {
  display: flex;
  justify-content: center;
  padding-top: 20px;
  margin-top: 8px;
  border-top: 1px solid var(--border-subtle);
}
</style>
