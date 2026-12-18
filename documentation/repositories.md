# Repositories

|                                     | Description                                |
|-------------------------------------|--------------------------------------------|
| FindBy<*something>                  | Find single entity by something            |
| FindManyBy<*something>              | Find many entities by somethinf            |
| Save                                | Persist entity (create or update)          |
| Create(entity *Entity) error        | Persist **new** entity in the database     |
| Update(entity *Entity) error        | Persist **existing** entityto the database |
| Find(id uuid.UUID) (*Entity, Error) | Find single entity by ID                   |
