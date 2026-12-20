# dict-manager

在网页上管理 Rime 个人词典。支持添加、编辑和删除中文词、英文词及快捷短语，按分类或关键词查找词条，并导出 Rime 词典文件。

## Docker 部署

将 `REGISTRY_URL` 和 `REGISTRY_NAME` 分别设为镜像仓库地址和命名空间。

```sh
docker run -d --name dict-manager \
  --restart unless-stopped \
  -p 8080:8080 \
  -v /srv/dict-data:/work \
  "docker.fortern.xyz/fortern/dict-manager:latest"
```

打开 [http://localhost:8080](http://localhost:8080) 即可管理词典。SQLite 数据库 `dict.db` 保存在 `dict-data` 卷中。
