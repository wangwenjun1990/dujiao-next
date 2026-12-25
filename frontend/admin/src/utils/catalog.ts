// 仅提供交付的连接没有可导入的商品、分类或价格。
export const usesLocalCatalog = (protocol?: string) => protocol?.trim().toLowerCase() === 'gpt-api'
