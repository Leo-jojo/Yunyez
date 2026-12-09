// Package store 定义持久化 repo 接口与 Postgres 实现，并为测试提供内存实现。
//
// 不负责：业务规则；校验与编排由调用方（session / agent）完成。
package store
