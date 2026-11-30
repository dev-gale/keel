import { Link } from '@umijs/max';
import { Button, Card, Result } from 'antd';

export default function Exception404() {
  return (
    <Card variant="borderless">
      <Result
        status="404"
        title="404"
        subTitle="抱歉，你访问的页面不存在。"
        extra={
          <Link to="/welcome" prefetch>
            <Button type="primary">返回工作台</Button>
          </Link>
        }
      />
    </Card>
  );
}
