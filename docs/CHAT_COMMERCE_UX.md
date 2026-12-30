# Chat commerce UX references

- [Meta Business Suite inbox](https://www.secure.facebook.com/business/learn/lessons/meta-business-suite-inbox-insights): unified inbox with distinct technology filters.
- [respond.io inbox](https://respond.io/help/inbox/managing-conversations-in-inbox): identify each source channel on the conversation itself, not just the contact name.
- [SleekFlow VTEX integration](https://help.sleekflow.io/integrations/vtex-integration): select catalog products in the chat and add/remove multiple lines with individual quantities.
- [Shopify draft orders](https://help.shopify.com/en/manual/fulfillment/managing-orders/create-orders/create-draft): items, customer and payment details belong to one order; invoice from the resulting record.

Packdee uses a workspace-scoped conversation identity consisting of page/phone-number ID and customer sender ID; channel names come from saved connections. A customer can contact multiple pages without mixing messages or lead attributes. A chat order is a single cart: a verified ad-bound product is initially selected when available, optional additional product lines can be added, and recipient, delivery, COD and total are shared. The backend validates every price and variant, locks stock in a consistent order and commits all item/stock changes atomically. The order's Page ID, verified platform, creator and recipient ID remain available in the order/receipt. Checkout invitation links remain single-product until a multi-item customer-cart contract is implemented.
